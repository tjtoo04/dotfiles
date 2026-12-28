# If not running interactively, don't do anything (leave this at the top of this file)
[[ $- != *i* ]] && return

# All the default Omarchy aliases and functions
# (don't mess with these directly, just overwrite them here!)
source ~/.local/share/omarchy/default/bash/rc

# Add your own exports, aliases, and functions here.
#
# Make an alias for invoking commands you use constantly
# alias p='python'
#

findprt() {
    sudo ss -lptn "sport = :$1"
}

findlgfiles() {
    # Default to root (/) if no directory argument is passed
    local target_dir="${1:-/}"

    sudo find "$target_dir" -xdev -type f -size +1G
}

export TERMINAL="/bin/ghostty"
export ANDROID_HOME="/home/tjtoo04/android_sdk"
export CHROME_EXECUTABLE="/var/lib/flatpak/exports/bin/com.google.Chrome"
export JAVA_HOME=/usr/lib/jvm/java-26-openjdk
export PATH="$JAVA_HOME/bin:$PATH"
export XDG_CURRENT_DESKTOP=wlroots

export PATH="$PATH:$ANDROID_HOME/cmdline-tools/latest/bin"
export PATH="$PATH:$ANDROID_HOME/emulator"
export PATH="$PATH:$ANDROID_HOME/platform-tools"
export PATH="$PATH:/opt/flutter/bin"
export PATH="$PATH":"$HOME/.pub-cache/bin"
export ANDROID_SDK_HOME=$HOME/.config/.android
export ANDROID_AVD_HOME=$HOME/.config/.android/avd

# NNN File Manager Config
export EDITOR="/bin/nvim"
BLK="04" CHR="04" DIR="04" EXE="00" REG="00" HARDLINK="00" SYMLINK="06" MISSING="00" ORPHAN="01" FIFO="0F" SOCK="0F" OTHER="02"
export NNN_FCOLORS="$BLK$CHR$DIR$EXE$REG$HARDLINK$SYMLINK$MISSING$ORPHAN$FIFO$SOCK$OTHER"
export NNN_COPIER="wl-copy"
export NNN_PLUG='p:preview-tui;c:fzcd;z:autojump;X:!hatchzip extract -y "$nnn";x:!hatchzip extract --keep-archive "$nnn";k:!hatchzip check "$nnn";M:-!glow -p "$nnn"'
export NNN_FIFO="/tmp/nnn.fifo"
export NNN_TERMINAL="/bin/ghostty"

#.NET
export DOTNET_ROOT=$HOME/.dotnet
export PATH=$PATH:$DOTNET_ROOT:$DOTNET_ROOT/tools

alias ls='eza -G --icons --git'
alias src='source ~/.bashrc'
alias dc='./Discord/discord > /dev/null 2>&1 &'
alias q='exit'
alias fm='nnn -e -H -x -a'

. "$HOME/.local/bin/env"

# Added by codebase-memory-mcp install
export PATH="/home/tjtoo04/.local/bin:$PATH"

# Pi
export PATH="/home/tjtoo04/.local/share/mise/installs/node/24.11.1/bin:$PATH"

# Flyline - enhanced Bash experience
enable -f /home/tjtoo04/.local/lib/libflyline.so flyline
export JAVA_HOME=/usr/lib/jvm/java-26-openjdk/
