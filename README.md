# 🚀 EdgeTunnel Auto-Deploy Telegram Bot

یک ربات تلگرامی نوشته شده با **Golang** برای استقرار خودکار و بی‌دردسر پروژه [EdgeTunnel](https://github.com/cmliu/edgetunnel) (VLESS/Trojan) روی ورکرها (Workers) و KV کلودفلر.

این ربات به شما اجازه می‌دهد تنها با ارسال یک Cloudflare API Token در تلگرام، صفر تا صد مراحل بیلد، ایجاد دیتابیس اختصاصی (KV)، همگام‌سازی و دیپلوی ورکر را به صورت کاملاً خودکار و بدون نیاز به اجرای دستی دستورات انجام دهید.

## ✨ ویژگی‌ها

* **استقرار صفر تا صد خودکار:** دانلود سورس کد، ایجاد KV موقت و یکتا، و دیپلوی مستقیم روی شبکه کلودفلر.
* **هم‌روندی بالا (Concurrency):** مدیریت همزمان چندین درخواست استقرار بدون بلاک شدن ربات (پیاده‌سازی شده با Goroutine).
* **لاگ‌گیری دوگانه (Dual Logging):** نمایش لاگ‌های زنده، تمیز و فارسی در رابط کاربری تلگرام برای کاربر، و لاگ‌های انگلیسی و استاندارد در کنسول سرور جهت مانیتورینگ.
* **امنیت بالا:** تولید رمز عبور کاملاً تصادفی و امن برای پنل ادمین (ADMIN).
* **آماده برای پروداکشن (Production-Ready):** دارای `Dockerfile` اختصاصی برای استقرار ایزوله و بدون وابستگی.
* **رابط کاربری تعاملی:** دارای دکمه‌های شیشه‌ای (Reply Keyboards) و مدیریت وضعیت (FSM) برای جلوگیری از خطای انسانی.

---

##  پیش‌نیازها

برای استفاده از این ربات، تنها به موارد زیر نیاز دارید:
1.  **توکن ربات تلگرام:** دریافتی از [@BotFather](https://t.me/BotFather).
2.  **Cloudflare API Token:** یک توکن کلودفلر با دسترسی‌های ویرایش (Edit) برای `Workers Scripts` و `Workers KV Storage`.

---

## 🛠 راه‌اندازی و استقرار (Deployment)

بهترین و پایدارترین روش برای اجرای این ربات، استفاده از **Docker** است تا نیازی به درگیری با نسخه‌های مختلف `Node.js` (برای Wrangler) و `Go` روی سرور اصلی خود نداشته باشید.

### روش اول: استقرار با Docker Compose (پیشنهادی)

۱. یک فایل به نام `docker-compose.yml` در سرور خود بسازید:
```yaml

services:
  edgetunnel-bot:
    build: .
    container_name: edgetunnel_bot
    restart: unless-stopped
    environment:
      - BOT_TOKEN=123456789:ABCdefGhIJKlmNoPQRsTUVwxyZ  # توکن ربات خود را اینجا قرار دهید

```

۲. کانتینر را اجرا کنید:

```bash
docker-compose up -d --build

```

### روش دوم: استقرار با Docker

```bash
# ساخت ایمیج
docker build -t edgetunnel-bot .

# اجرای کانتینر
docker run -d --name et-bot --restart always -e BOT_TOKEN="YOUR_TELEGRAM_TOKEN_HERE" edgetunnel-bot

```

### روش سوم: استقرار دستی (Bare Metal)

اگر نمی‌خواهید از داکر استفاده کنید، باید ابزارهای `Go` (نسخه ۱.۲۰+) و `Node.js / npm` روی سرور نصب باشند.

```bash
# ۱. نصب پیش‌نیازهای کلودفلر
npm install -g wrangler

# ۲. کلون کردن مخزن
git clone [https://github.com/YOUR_USERNAME/edgetunnel-bot.git](https://github.com/YOUR_USERNAME/edgetunnel-bot.git)
cd edgetunnel-bot

# ۳. بیلد پروژه گو
go build -o edgebuilder main.go

# ۴. اجرا
export BOT_TOKEN="YOUR_TELEGRAM_TOKEN_HERE"
./edgebuilder

```

---

## 📖 راهنمای استفاده کاربر در تلگرام

۱. ربات را استارت کنید (`/start`).
۲. از منوی پایین صفحه، دکمه **"🚀 استقرار ورکر جدید (Deploy)"** را انتخاب کنید.
۳. ربات از شما یک **API Token کلودفلر** درخواست می‌کند.
۴. مراحل دریافت توکن:

* وارد داشبورد کلودفلر شوید.
* به مسیر `My Profile > API Tokens` بروید.
* روی `Create Token` کلیک کنید و تمپلیت `Edit Cloudflare Workers` را انتخاب کنید.
* مطمئن شوید دسترسی‌های `Workers Scripts` و `Workers KV` روی `Edit` باشند.
* توکن نهایی را کپی کرده و برای ربات ارسال کنید.
۵. ربات مراحل ساخت را آغاز کرده و لاگ‌ها را در همان پیام آپدیت می‌کند. در نهایت لینک ورکر و رمز عبور ادمین برای شما ارسال خواهد شد.

---

## 📝 متغیرهای محیطی (Environment Variables)

| متغیر | توضیحات | وضعیت |
| --- | --- | --- |
| `BOT_TOKEN` | توکن اصلی ربات تلگرام شما (دریافتی از بات‌فادر) | **اجباری** |

---
## 🔗 سورس و پروژه اصلی (Upstream Project)

این ربات صرفاً به عنوان یک ابزار اتوماسیون و استقرار (Deployer) عمل می‌کند. هسته اصلی کدهای ورکر (فایل `_worker.js`) که توسط این ربات دانلود و روی کلودفلر دیپلوی می‌شود، متعلق به پروژه قدرتمند **[cmliu/edgetunnel](https://github.com/cmliu/edgetunnel)** است. 

تمام اعتبارات مربوط به منطق روتینگ VLESS/Trojan روی کلودفلر به توسعه‌دهندگان این مخزن تعلق دارد و ربات ما تنها فرآیند نصب و راه‌اندازی آن را برای کاربران نهایی ساده‌سازی می‌کند.

---

## 🤝 مشارکت (Contributing)

هرگونه Pull Request برای بهبود کدها، اضافه کردن دیتابیس (مثل PostgreSQL یا Redis برای ذخیره لاگ‌ها) و بهینه‌سازی فرآیند بیلد با کمال میل پذیرفته می‌شود!

## 📜 لایسنس

این پروژه تحت لایسنس [MIT](https://www.google.com/search?q=MIT+LICENSE) منتشر شده است. استفاده و تغییر در آن برای عموم آزاد است.

