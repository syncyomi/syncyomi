import {
  createRouter,
  createWebHistory,
  type Router,
  type RouteRecordRaw,
  type RouterHistory,
} from "vue-router";
import { baseUrl } from "@/utils";
import { useAuthStore } from "@/store/auth/authStore";

const HOME_PATH = "/overview";

const routes: RouteRecordRaw[] = [
  {
    path: "/login",
    name: "Login",
    component: () => import("@/views/LoginView.vue"),
  },
  {
    path: "/onboard",
    name: "Onboard",
    component: () => import("@/views/OnBoardView.vue"),
  },
  {
    path: "/",
    component: () => import("@/layouts/AppShell.vue"),
    meta: { requiresAuth: true },
    redirect: HOME_PATH,
    children: [
      {
        path: "overview",
        name: "Overview",
        component: () => import("@/views/OverviewView.vue"),
      },
      {
        path: "keys",
        name: "Keys",
        component: () => import("@/views/KeysView.vue"),
      },
      {
        path: "logs",
        name: "Logs",
        component: () => import("@/views/LogsView.vue"),
      },
      {
        path: "notifications",
        name: "Notifications",
        component: () => import("@/views/NotificationsView.vue"),
      },
      {
        path: "settings",
        name: "Settings",
        component: () => import("@/views/SettingsView.vue"),
      },
      {
        path: "whats-new",
        name: "WhatsNew",
        component: () => import("@/views/WhatsNewView.vue"),
      },
    ],
  },
  {
    path: "/:catchAll(.*)",
    redirect: HOME_PATH,
  },
];

export function createAppRouter(history: RouterHistory): Router {
  const router = createRouter({ history, routes });

  router.beforeEach((to) => {
    const authStore = useAuthStore();
    const requiresAuth = to.matched.some((record) => record.meta.requiresAuth);

    if (!authStore.isAuthenticated && requiresAuth) {
      return { name: "Login" };
    }
    if (authStore.isAuthenticated && (to.name === "Login" || to.name === "Onboard")) {
      return { path: HOME_PATH };
    }
    return true;
  });

  return router;
}

export default createAppRouter(createWebHistory(baseUrl()));
