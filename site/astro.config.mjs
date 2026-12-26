import starlight from "@astrojs/starlight";
import { defineConfig } from "astro/config";
import mermaid from "astro-mermaid";
import starlightLinksValidator from "starlight-links-validator";

const repo = "https://github.com/kewldan/Wozniak";

// GitHub Pages serves the site from /Wozniak, so links in the pages start with
// that prefix too. The links validator fails the build when one is broken.
export default defineConfig({
  site: "https://kewldan.github.io",
  base: "/Wozniak",
  integrations: [
    // Must come before Starlight: it takes the mermaid code blocks.
    mermaid({
      theme: "neutral",
      autoTheme: true,
      mermaidConfig: {
        gantt: { useWidth: 800, fontSize: 15, sectionFontSize: 15, barHeight: 30, barGap: 6, leftPadding: 110 },
      },
    }),
    starlight({
      title: "Wozniak",
      logo: { src: "./src/assets/logo.svg" },
      locales: { root: { label: "Русский", lang: "ru" } },
      social: [{ icon: "github", label: "GitHub", href: repo }],
      editLink: { baseUrl: `${repo}/edit/main/site/` },
      customCss: ["@fontsource-variable/manrope", "./src/styles/theme.css"],
      components: { MarkdownContent: "./src/components/MarkdownContent.astro" },
      plugins: [starlightLinksValidator()],
      sidebar: [
        {
          label: "Пользователям",
          items: [
            "guide/quick-start",
            "guide/add-job",
            "guide/panel",
            "guide/machines",
            "guide/telegram",
            "guide/access",
            "guide/update",
            "guide/troubleshooting",
          ],
        },
        {
          label: "Что делать, если…",
          items: [
            "guide/states",
            "guide/states/failed",
            "guide/states/finish-overdue",
            "guide/states/start-overdue",
            "guide/states/pending",
            "guide/states/running",
            "guide/states/succeeded",
            "guide/states/machine-down",
          ],
        },
        {
          label: "Developers",
          items: [
            "dev/architecture",
            "dev/state-model",
            "dev/api",
            "dev/configuration",
            "dev/database",
            "dev/development",
            "dev/testing",
            "dev/stand",
            "dev/backlog",
          ],
        },
      ],
    }),
  ],
});
