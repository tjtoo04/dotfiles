-- bootstrap lazy.nvim, LazyVim and your plugins
require("config.lazy")

-- nnn layout
vim.g["nnn#layout"] = {
  window = {
    width = 0.5,
    height = 0.6,
    highlight = "Comment",
  },
}

vim.filetype.add({
  extension = {
    cshtml = "razor",
  },
})
