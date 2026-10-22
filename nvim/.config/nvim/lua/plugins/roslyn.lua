return {
  {
    "neovim/nvim-lspconfig",
    opts = {
      servers = {
        html = {
          -- Explicitly tell the HTML LSP it needs to monitor razor files
          filetypes = { "html", "shtml", "razor", "cshtml" },
          init_options = {
            provideFormatter = true,
            embeddedLanguages = {
              css = true,
              javascript = true,
            },
          },
        },
      },
      -- Ensure snippet capabilities are assigned appropriately by LazyVim
      setup = {
        html = function(_, opts)
          -- LazyVim natively forces capabilities integration, but we can double-ensure it
          opts.capabilities = opts.capabilities or vim.lsp.protocol.make_client_capabilities()
          opts.capabilities.textDocument.completion.completionItem.snippetSupport = true
        end,
      },
    },
  },
  {
    "seblyng/roslyn.nvim",
    ---@module 'roslyn.config'
    ---@type RoslynNvimConfig
    opts = {
      filewatching = "off",
      -- your configuration comes here; leave empty for default settings
      html = {
        enabled = true,
      },
    },
    ft = { "cs", "razor" },
  },
  -- {
  --   "jlcrochet/vim-razor",
  -- },
}
