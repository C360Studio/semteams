import { sveltekit } from "@sveltejs/kit/vite";
import { loadEnv } from "vite";
import { defineConfig } from "vitest/config";

export default defineConfig(({ mode }) => ({
  plugins: [sveltekit()],
  server: {
    // Caddy normally sends these to the backend. On Vite's own port (`task dev`,
    // `task dev:docker`) the page must still learn who is signed in.
    proxy: { "/auth": `http://${loadEnv(mode, process.cwd(), "BACKEND_HOST").BACKEND_HOST || "localhost:8080"}` },
  },
  test: {
    include: ["src/**/*.{test,spec}.{js,ts}"],
    environment: "jsdom",
    globals: true,
    setupFiles: ["src/tests/setup.ts"],
    typecheck: {
      tsconfig: "./tsconfig.vitest.json",
    },
  },
  resolve: {
    conditions: ["browser"],
  },
}));
