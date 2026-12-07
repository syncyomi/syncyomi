import "./index.css";
import "@fontsource-variable/inter";
import "./fonts.css";
import "@fontsource/jetbrains-mono/400.css";
import { createApp } from "vue";
import App from "./App.vue";
import { registerPlugins } from "@/plugins";

declare global {
  interface Window {
    APP: APP;
  }
}

window.APP = window.APP || {};

const app = createApp(App);

registerPlugins(app);

app.mount("#app");
