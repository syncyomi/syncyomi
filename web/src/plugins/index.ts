import type { App } from "vue";
import { VueQueryPlugin } from "@tanstack/vue-query";
import pinia from "../store";
import router from "../router";

export function registerPlugins(app: App) {
  app.use(router).use(pinia).use(VueQueryPlugin);
}
