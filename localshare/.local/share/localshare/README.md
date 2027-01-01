# LocalShare

LocalShare is a file server for the local network. It serves the folder `/usr/share/localshare`. Other devices in the same network can browse files, download files, and upload files. Large transfers continue after a network error.

The server listens on port `8080` by default. The default address is:

```text
http://<server-ip>:8080/
```

Find the LAN URL with:

```bash
ip -4 -o addr show dev wlan0 | awk '{split($4,a,"/"); print "http://"a[1]":8080/"}'
```

Use the `wlan0` address. Ignore `docker0`, `br-*`, and `tailscale0`. The router gives the address by DHCP, so set a DHCP reservation to keep it.

## Requirements

- Go 1.24 or later.
- GNU Stow.
- systemd.
- Root access for the system service install.

## Install the files

The `localshare` folder is a GNU Stow package in this dotfiles repository. Run the install script in the repository root as the root README shows. Stow links the package to `~/.local/share/localshare`.

## Build and install the binary

```bash
cd ~/.local/share/localshare
go build -o /tmp/localshare-build .
sudo install -m 0755 /tmp/localshare-build /usr/local/bin/localshare
rm /tmp/localshare-build
```

## Install and start the system service

```bash
sudo install -m 0644 ~/.local/share/localshare/deploy/localshare.service /etc/systemd/system/localshare.service
sudo systemctl daemon-reload
sudo systemctl enable --now localshare
```

The service starts at boot. It restarts after a failure. It writes log lines to the system journal.

## Update the running service

Run these commands after you change the source:

```bash
cd ~/.local/share/localshare
go test ./...
go build -o /tmp/localshare-build .
sudo install -m 0755 /tmp/localshare-build /usr/local/bin/localshare
rm /tmp/localshare-build
sudo systemctl restart localshare
systemctl status localshare --no-pager
```

Reload the open LocalShare page in the browser one time. The page is embedded in the binary.

## Check the service

```bash
systemctl status localshare
curl http://127.0.0.1:8080/health
journalctl -u localshare
```

Open `http://<server-ip>:8080/` in a browser on another device.

## Stop or remove the service

```bash
sudo systemctl disable --now localshare
sudo rm /etc/systemd/system/localshare.service
sudo systemctl daemon-reload
```

## Options

Pass an option in the service file or on the command line:

- `-addr`: listen address. The default is `0.0.0.0`.
- `-port`: listen port. The default is `8080`.
- `-root`: shared folder. The default is `/usr/share/localshare`.
- `-token`: a shared access token. The default is an empty string. The server also reads the `LOCALSHARE_TOKEN` environment variable.
- `-upload-ttl`: lifetime of a partial upload before cleanup. The default is `24h`.
- `-clean-interval`: time between cleanup runs. The default is `1h`.

## Run tests

```bash
cd ~/.local/share/localshare
go test ./...
```
