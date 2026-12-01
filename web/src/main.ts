import { createPinia } from 'pinia'
import { createApp } from 'vue'

// Element Plus 按需（v0.28 打包批）：模板组件由 unplugin-vue-components 自动按需
// 引入（含样式），全量注册与 dist/index.css 退役；此处只补模板解析器覆盖不到的
// 样式——程序化调用的 ElMessage / ElMessageBox 与 v-loading 指令（直接 import JS
// 不带样式）。中文 locale 移至 App.vue 的 ElConfigProvider。
import 'element-plus/es/components/message-box/style/css'
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/loading/style/css'

import App from './App.vue'
import router from './router'
import './styles/main.css'
import { initSW } from './utils/swClient'
import { initTheme } from './utils/theme'

initTheme() // 主题（浅色默认 / 藏蓝 / 深色）挂载前落到 <html data-theme> 并回填响应式状态（index.html 内联脚本已先落一次，防首帧闪色）
initSW() // SW 预缓存（v0.46 起）：仅生产构建注册；v0.98.2 静默交接——mount 前发现 waiting 新版即整页交接，会话内永不打扰；自带 ?nosw 注销与失败降级

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.mount('#app')
