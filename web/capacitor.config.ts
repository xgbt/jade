import type { CapacitorConfig } from '@capacitor/cli'

const config: CapacitorConfig = {
  appId: 'com.xgbt.jade',
  appName: 'Jade',
  webDir: 'dist',
  server: {
    androidScheme: 'https',
    // Local Android development talks to an HTTP Kratos server. Release builds
    // must use HTTPS and remove cleartext traffic.
    cleartext: true,
  },
}

export default config
