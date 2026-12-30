import type { CapacitorConfig } from '@capacitor/cli'

const config: CapacitorConfig = {
  appId: 'com.xgbt.spotter',
  appName: 'Spotter',
  webDir: 'dist',
  server: {
    androidScheme: 'https',
    // 本地 Android 开发访问 HTTP 的 Kratos 服务；正式版必须改用 HTTPS 并移除明文流量。
    cleartext: true,
  },
}

export default config
