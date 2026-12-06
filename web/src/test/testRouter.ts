import { createMemoryHistory, createRouter, type Router } from "vue-router";
import { defineComponent, h } from "vue";

const PAGE_NAMES = ["Overview", "Keys", "Logs", "Notifications", "Settings", "WhatsNew", "Login"] as const;

const pagePath = (name: string): string =>
  name === "WhatsNew" ? "/whats-new" : `/${name.toLowerCase()}`;

const Page = defineComponent({ render: () => h("h1", { tabindex: -1 }, "Page") });

export const createTestRouter = async (initialPath = "/keys"): Promise<Router> => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: PAGE_NAMES.map((name) => ({ path: pagePath(name), name, component: Page })),
  });
  await router.push(initialPath);
  await router.isReady();
  return router;
};
