# Install instructions

## Requires GNU Stow

- Run `chmod +x install.sh`
- Run `./install.sh`

## LocalShare file server

The `localshare` package is a local network file server. The full guide is in `localshare/.local/share/localshare/README.md`.

Build and install the binary, then install and start the system service:

```bash
cd ~/.local/share/localshare
go build -o /tmp/localshare-build .
sudo install -m 0755 /tmp/localshare-build /usr/local/bin/localshare
rm /tmp/localshare-build
sudo install -m 0644 ~/.local/share/localshare/deploy/localshare.service /etc/systemd/system/localshare.service
sudo systemctl daemon-reload
sudo systemctl enable --now localshare
```

Open `http://<server-ip>:8080/` on another device in the network. The server creates the shared folder `/usr/share/localshare` at startup.

## Update LocalShare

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

Find the LAN URL with:

```bash
ip -4 -o addr show dev wlan0 | awk '{split($4,a,"/"); print "http://"a[1]":8080/"}'
```

Use the `wlan0` address. Ignore `docker0`, `br-*`, and `tailscale0`. The router gives the address by DHCP, so set a DHCP reservation to keep it.
