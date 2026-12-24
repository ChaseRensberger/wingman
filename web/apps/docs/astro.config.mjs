import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";

export default defineConfig({
  site: "https://docs.wingman.actor",
  integrations: [
    starlight({
      title: "Wingman",
      components: {
        PageTitle: "./src/components/PageTitle.astro",
        SiteTitle: "./src/components/SiteTitle.astro",
        ThemeProvider: "./src/components/ThemeProvider.astro",
        ThemeSelect: "./src/components/ThemeSelect.astro",
      },
      customCss: ["./src/styles/custom.css"],
      favicon: "/icon-32.png",
      pagination: false,
      social: [
        {
          icon: "github",
          label: "GitHub",
          href: "https://github.com/chaserensberger/wingman",
        },
        // {
        //   icon: "discord",
        //   label: "Discord",
        //   href: "https://discord.gg/Mw4KURek3Q",
        // },
      ],
      sidebar: [
        {
          label: "Start Here",
          items: [
            { label: "Introduction", link: "/" },
            { label: "Quickstart", slug: "start-here/quickstart" },
          ],
        },
        {
          label: "Using Wingman",
          items: [
            { slug: "use-wingman/web-ui" },
            { slug: "use-wingman/command-line" },
            { slug: "concepts/agents" },
            { slug: "concepts/sessions" },
            { slug: "concepts/tools" },
            { slug: "configure/permissions" },
          ],
        },
        {
          label: "Configuration",
          items: [
            { slug: "configure/config" },
            { slug: "configure/providers" },
            { slug: "configure/models" },
            { slug: "configure/project-instructions" },
            { slug: "configure/skills" },
            { slug: "configure/macros" },
            { slug: "configure/mcp" },
          ],
        },
        {
          label: "Development",
          items: [
            { slug: "build-clients/http-api-basics" },
            { slug: "build-clients/go-sdk" },
            { slug: "build-clients/typescript-sdk" },
            { slug: "build-clients/streaming-events" },
            { slug: "concepts/plugins" },
            { slug: "extend/go-executable-plugins" },
            { slug: "extend/embed-wingman" },
            { slug: "extend/wingmodels" },
          ],
        },
        {
          label: "Reference",
          items: [
            { slug: "reference/cli" },
            { slug: "reference/config-schema" },
            { slug: "reference/referenceapi" },
            { slug: "extend/rpc-plugin-protocol" },
            { slug: "concepts/authentication" },
            { slug: "use-wingman/run-server" },
            { slug: "use-wingman/docker" },
            { slug: "use-wingman/observability" },
          ],
        },
      ],
    }),
  ],
});
