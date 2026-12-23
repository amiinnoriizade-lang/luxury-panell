/*
 * تنظیمات اتصال به API
 * برای اتصال به بک‌اند واقعی:
 * 1) API_MODE را روی "live" بگذارید.
 * 2) API_BASE_URL را آدرس بک‌اند خودتان قرار دهید.
 * 3) مسیرها و نام فیلدها را مطابق API پروژه در همین فایل تنظیم کنید.
 */
window.LUXURY_CONFIG = {
  API_MODE: "demo", // "demo" یا "live"
  API_BASE_URL: "", // مثال: "https://panel.example.com"
  REFRESH_INTERVAL_MS: 30000,
  ENDPOINTS: {
    summary: "/api/dashboard/summary",
    traffic: "/api/dashboard/traffic",
    servers: "/api/servers",
    protocols: "/api/protocols"
  },
  // اگر API شما نام فیلدهای متفاوتی دارد، نگاشت را در normalize... داخل app.js تغییر دهید.
  REQUEST_HEADERS: {
    "Accept": "application/json"
    // "Authorization": "Bearer YOUR_TOKEN"
  }
};
