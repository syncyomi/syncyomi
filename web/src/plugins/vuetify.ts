/**
 * plugins/vuetify.ts
 *
 * Framework documentation: https://vuetifyjs.com`
 */

// Styles
import "@mdi/font/css/materialdesignicons.css";
import "vuetify/styles";

// Composables
import { createVuetify } from "vuetify";
import { mdi } from "vuetify/iconsets/mdi";

// https://vuetifyjs.com/en/introduction/why-vuetify/#feature-guides
export default createVuetify({
  icons: {
    defaultSet: "mdi",
    sets: {
      mdi,
    },
  },
  theme: {
    defaultTheme: "dark",
    themes: {
      light: {
        colors: {
          background: "#FAFAFA",
          "on-background": "#09090B",
          surface: "#FFFFFF",
          "on-surface": "#09090B",
          primary: "#2563EB",
        },
      },
      dark: {
        colors: {
          background: "#0A0A0A",
          "on-background": "#FAFAFA",
          surface: "#171717",
          "on-surface": "#FAFAFA",
          primary: "#60A5FA",
        },
      },
    },
  },
});
