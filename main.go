package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
)

const (
	StateNone = iota
	StateWaitingForToken
)

type UserSession struct {
	State int
}

var (
	sessionMutex sync.Mutex
	userSessions = make(map[int64]*UserSession)
	BotToken     = "YOUR_TELEGRAM_BOT_TOKEN"

	// تعریف دکمه‌های رابط کاربری
	mainMenu = tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🚀 استقرار ورکر جدید (Deploy)"),
		),
	)
	cancelMenu = tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("❌ انصراف از عملیات"),
		),
	)
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	if os.Getenv("BOT_TOKEN") != "" {
		BotToken = os.Getenv("BOT_TOKEN")
	}

	bot, err := tgbotapi.NewBotAPI(BotToken)
	if err != nil {
		log.Fatalf("Fatal Error: Failed to start Telegram Bot: %v", err)
	}

	bot.Debug = false
	log.Printf("Service started successfully. Bot username: @%s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil {
			continue
		}
		go handleUpdate(bot, update.Message)
	}
}

func handleUpdate(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) {
	chatID := msg.Chat.ID
	username := msg.Chat.UserName

	sessionMutex.Lock()
	session, exists := userSessions[chatID]
	if !exists {
		session = &UserSession{State: StateNone}
		userSessions[chatID] = session
	}
	sessionMutex.Unlock()

	// پردازش دکمه انصراف
	if msg.Text == "❌ انصراف از عملیات" || msg.Command() == "cancel" {
		log.Printf("[User: %s | ID: %d] Operation cancelled by user.", username, chatID)
		sessionMutex.Lock()
		session.State = StateNone
		sessionMutex.Unlock()

		reply := tgbotapi.NewMessage(chatID, "🚫 عملیات لغو شد.")
		reply.ReplyMarkup = mainMenu
		bot.Send(reply)
		return
	}

	// پردازش دستورات و دکمه اصلی استقرار
	if msg.Text == "🚀 استقرار ورکر جدید (Deploy)" || msg.Command() == "deploy" || msg.Command() == "start" {
		log.Printf("[User: %s | ID: %d] Triggered Deploy/Start menu.", username, chatID)
		sessionMutex.Lock()
		session.State = StateWaitingForToken
		sessionMutex.Unlock()

		guideText := "🔑 *لطفاً API Token کلودفلر خود را ارسال کنید.*\n\n" +
			"💡 *یادآوری:*\n" +
			"در داشبورد Cloudflare از مسیر `My Profile > API Tokens` یک توکن با تمپلیت *Edit Cloudflare Workers* ساخته و در اینجا ارسال کنید."

		reply := tgbotapi.NewMessage(chatID, guideText)
		reply.ParseMode = "Markdown"
		reply.ReplyMarkup = cancelMenu // نمایش دکمه انصراف در این مرحله
		bot.Send(reply)
		return
	}

	// مدیریت وضعیت کاربر هنگام دریافت توکن
	sessionMutex.Lock()
	currentState := session.State
	sessionMutex.Unlock()

	if currentState == StateWaitingForToken {
		apiToken := msg.Text
		if len(apiToken) < 20 {
			log.Printf("[User: %s | ID: %d] Invalid token format received.", username, chatID)
			bot.Send(tgbotapi.NewMessage(chatID, "❌ توکن ارسال شده معتبر به نظر نمی‌رسد. لطفاً مجدداً بررسی و ارسال کنید."))
			return
		}

		log.Printf("[User: %s | ID: %d] Valid token format received. Initiating background deployment...", username, chatID)

		sessionMutex.Lock()
		session.State = StateNone
		sessionMutex.Unlock()

		reply := tgbotapi.NewMessage(chatID, "✅ توکن دریافت شد. فرآیند استقرار در سرور آغاز شد... ⏳")
		reply.ReplyMarkup = mainMenu // بازگرداندن کیبورد اصلی
		bot.Send(reply)

		go startDeployment(bot, chatID, username, apiToken)
	}
}

func startDeployment(bot *tgbotapi.BotAPI, chatID int64, username string, apiToken string) {
	log.Printf("[Worker | User: %s] Beginning deployment workflow.", username)

	logMsg, err := bot.Send(tgbotapi.NewMessage(chatID, "🚀 **وضعیت استقرار EdgeTunnel**\n\n⏳ [1/6] در حال آماده‌سازی منابع..."))
	if err != nil {
		log.Printf("[Worker | User: %s] ERROR: Could not send initial telegram message: %v", username, err)
		return
	}

	// تابع دوگانه برای ثبت لاگ در سرور (انگلیسی) و آپدیت پیام در تلگرام (فارسی)
	updateLog := func(persianStatus string, englishLog string) {
		log.Printf("[Worker | User: %s] %s", username, englishLog)

		edit := tgbotapi.NewEditMessageText(chatID, logMsg.MessageID, persianStatus)
		edit.ParseMode = "Markdown"
		_, err := bot.Send(edit)
		if err != nil {
			log.Printf("[Worker | User: %s] Warning: Failed to edit Telegram message: %v", username, err)
		}
	}

	// ۱. ساخت پوشه موقت
	tmpDir, err := os.MkdirTemp("", "edgetunnel-*")
	if err != nil {
		updateLog(
			fmt.Sprintf("❌ **خطا در ساخت پوشه موقت:**\n`%v`", err),
			fmt.Sprintf("ERROR: Failed to create temp directory: %v", err),
		)
		return
	}
	defer os.RemoveAll(tmpDir)

	// ۲. دانلود سورس کد
	updateLog(
		"⏳ [2/6] در حال دریافت کدهای `_worker.js` از مخزن گیت‌هاب...",
		"Step [2/6]: Downloading _worker.js from GitHub...",
	)
	workerURL := "https://raw.githubusercontent.com/cmliu/edgetunnel/main/_worker.js"
	resp, err := http.Get(workerURL)
	if err != nil || resp.StatusCode != http.StatusOK {
		updateLog(
			fmt.Sprintf("❌ **خطا در ارتباط با گیت‌هاب:**\n`%v`", err),
			fmt.Sprintf("ERROR: Failed to download from GitHub: %v | Status: %d", err, resp.StatusCode),
		)
		return
	}
	defer resp.Body.Close()

	workerCodePath := filepath.Join(tmpDir, "_worker.js")
	outFile, err := os.Create(workerCodePath)
	if err != nil {
		updateLog(
			fmt.Sprintf("❌ **خطا در ذخیره‌سازی فایل:**\n`%v`", err),
			fmt.Sprintf("ERROR: Failed to save _worker.js locally: %v", err),
		)
		return
	}
	io.Copy(outFile, resp.Body)
	outFile.Close()

	// تولید مقادیر یکتا
	timestamp := time.Now().Unix()
	adminPassword := generateRandomPassword(16)
	workerName := fmt.Sprintf("edgetunnel-%d", timestamp)
	uniqueKVTitle := fmt.Sprintf("KV_%d", timestamp)

	// ۳. ساخت KV Namespace
	updateLog(
		"⏳ [3/6] در حال ارتباط با کلودفلر جهت ساخت فضای ذخیره‌سازی ابری...",
		fmt.Sprintf("Step [3/6]: Creating unique KV Namespace '%s' in Cloudflare...", uniqueKVTitle),
	)

	cmdKV := exec.Command("npx", "wrangler", "kv", "namespace", "create", uniqueKVTitle)
	cmdKV.Dir = tmpDir
	cmdKV.Env = append(os.Environ(), "CLOUDFLARE_API_TOKEN="+apiToken)

	var kvOut bytes.Buffer
	cmdKV.Stdout = &kvOut
	cmdKV.Stderr = &kvOut

	if err := cmdKV.Run(); err != nil {
		updateLog(
			fmt.Sprintf("❌ **خطا در ساخت دیتابیس کلودفلر (KV):**\n```\n%s\n```", kvOut.String()),
			fmt.Sprintf("ERROR: Wrangler KV creation failed. Output: %s", kvOut.String()),
		)
		return
	}

	reJSON := regexp.MustCompile(`"id"\s*:\s*"([a-f0-9]{32})"`)
	matches := reJSON.FindStringSubmatch(kvOut.String())
	if len(matches) < 2 {
		reTOML := regexp.MustCompile(`id\s*=\s*"([a-f0-9]{32})"`)
		matches = reTOML.FindStringSubmatch(kvOut.String())
	}

	if len(matches) < 2 {
		updateLog(
			fmt.Sprintf("❌ **خطا در استخراج شناسه دیتابیس (KV ID). خروجی:**\n```\n%s\n```", kvOut.String()),
			fmt.Sprintf("ERROR: Could not parse KV ID from output. Output: %s", kvOut.String()),
		)
		return
	}
	kvID := matches[1]
	log.Printf("[Worker | User: %s] Success: Extracted KV ID: %s", username, kvID)

	// ۴. ساخت پیکربندی (Wrangler.toml)
	updateLog(
		"⏳ [4/6] در حال ایجاد پیکربندی ساختاریافته (wrangler.toml)...",
		"Step [4/6]: Generating configuration file (wrangler.toml)...",
	)

	// توجه: نام binding همچنان "KV" می‌ماند تا کد worker.js بدون مشکل کار کند
	tomlContent := fmt.Sprintf(`name = "%s"
main = "_worker.js"
compatibility_date = "%s"

[vars]
ADMIN = "%s"

[[kv_namespaces]]
binding = "KV"
id = "%s"
`, workerName, time.Now().Format("2006-01-02"), adminPassword, kvID)

	tomlPath := filepath.Join(tmpDir, "wrangler.toml")
	if err := os.WriteFile(tomlPath, []byte(tomlContent), 0644); err != nil {
		updateLog(
			fmt.Sprintf("❌ **خطا در ایجاد فایل کانفیگ:**\n`%v`", err),
			fmt.Sprintf("ERROR: Failed to write wrangler.toml: %v", err),
		)
		return
	}

	// ۵. دیپلوی ورکر
	updateLog(
		"⏳ [5/6] در حال استقرار نهایی ورکر روی کلودفلر (لطفاً صبور باشید)...",
		fmt.Sprintf("Step [5/6]: Deploying worker '%s' to Cloudflare network...", workerName),
	)

	cmdDeploy := exec.Command("npx", "wrangler", "deploy")
	cmdDeploy.Dir = tmpDir
	cmdDeploy.Env = append(os.Environ(), "CLOUDFLARE_API_TOKEN="+apiToken)

	var cmdDeployOut bytes.Buffer
	cmdDeploy.Stdout = &cmdDeployOut
	cmdDeploy.Stderr = &cmdDeployOut

	if err := cmdDeploy.Run(); err != nil {
		updateLog(
			fmt.Sprintf("❌ **خطا در مرحله دیپلوی نهایی:**\n```\n%s\n```", cmdDeployOut.String()),
			fmt.Sprintf("ERROR: Wrangler deployment failed. Output: %s", cmdDeployOut.String()),
		)
		return
	}

	urlRe := regexp.MustCompile(`https://[a-zA-Z0-9-_.]+\.workers\.dev`)
	workerURLMatches := urlRe.FindString(cmdDeployOut.String())
	if workerURLMatches == "" {
		workerURLMatches = fmt.Sprintf("https://%s.workers.dev", workerName)
	}

	// ۶. تکمیل فرآیند
	successPersianText := fmt.Sprintf("🎉 **پروژه EdgeTunnel با موفقیت مستقر شد!**\n\n"+
		"🌐 **لینک ورکر شما:**\n`%s`\n\n"+
		"🔐 **رمز عبور پنل ادمین (ADMIN):**\n`%s`\n\n"+
		"🔗 **لینک ورود به پنل ادمین:**\n%s/admin", 
		workerURLMatches, adminPassword, workerURLMatches)

	successEnglishLog := fmt.Sprintf("Step [6/6]: SUCCESS! Deployment complete. Worker URL: %s", workerURLMatches)

	updateLog(successPersianText, successEnglishLog)
}

func generateRandomPassword(length int) string {
	bytes := make([]byte, length/2)
	if _, err := rand.Read(bytes); err != nil {
		return "SecurePass2026!"
	}
	return hex.EncodeToString(bytes)
}
