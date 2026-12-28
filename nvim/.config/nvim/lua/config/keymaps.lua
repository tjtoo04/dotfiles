-- Keymaps are automatically loaded on the VeryLazy event
-- Default keymaps that are always set= https://github.com/LazyVim/LazyVim/blob/main/lua/lazyvim/config/keymaps.lua
-- Add any additional keymaps here
local opts = { noremap = true, silent = true }

vim.keymap.set("n", "<C-d>", "<C-d>zz", { remap = true })
vim.keymap.set("n", "<C-u>", "<C-u>zz", { remap = true })

vim.keymap.set("n", "<Leader>e", ":NnnPicker<Return>", { remap = true })

-- Save file and quit
vim.keymap.set("n", "<Leader>w", ":update<Return>", opts)
vim.keymap.set("n", "<Leader>q", ":quit<Return>", opts)
vim.keymap.set("n", "<Leader>Q", ":qa<Return>", opts)

-- Tabs
vim.keymap.set("n", "<leader>te", ":tabedit ")
vim.keymap.set("n", "<tab>", ":tabnext<Return>", opts)
vim.keymap.set("n", "<s-tab>", ":tabprev<Return>", opts)
vim.keymap.set("n", "<leader>tw", ":bd<Return>", opts)

-- Split window
vim.keymap.set("n", "ss", ":split<Return>", opts)
vim.keymap.set("n", "sv", ":vsplit<Return>", opts)

-- Move window
vim.keymap.set("n", "sh", "<C-w>h")
vim.keymap.set("n", "sk", "<C-w>k")
vim.keymap.set("n", "sj", "<C-w>j")
vim.keymap.set("n", "sl", "<C-w>l")

-- Resize window
vim.keymap.set("n", "<C-S-h>", "<C-w><")
vim.keymap.set("n", "<C-S-l>", "<C-w>>")
vim.keymap.set("n", "<C-S-k>", "<C-w>+")
vim.keymap.set("n", "<C-S-j>", "<C-w>-")

-- Open markdown in preview
vim.keymap.set("n", "<leader>pm", function()
  local file = vim.fn.shellescape(vim.fn.expand("%:p"))
  Snacks.terminal("glow -p " .. file, {
    win = { position = "float", border = "rounded" },
  })
end)
