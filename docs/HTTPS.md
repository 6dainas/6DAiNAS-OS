# HTTPS for the web UI

Without HTTPS, anyone who can listen in on the network can read the admin password and the session tokens. The gateway can serve the web UI and every API over HTTPS. It is off by default.

## Turn it on

1. In `/etc/6dainas-os/gateway.ini`, in the `[gateway]` section, set:

   ```ini
   HTTPS=true
   ```

2. Restart the gateway: `sudo systemctl restart 6dainas-gateway`
3. Open `https://<address of the NAS>`.

Plain HTTP then redirects to HTTPS. If the settings can't be used, or the HTTPS port is taken, the web UI stays on HTTP and the reason is in `/var/log/6dainas-os/gateway.log`.

## Certificates

**Self-signed (default).** The gateway makes its own certificate, so browsers show a warning the first time. Compare the fingerprint the browser shows with the one on the NAS before you accept it. The certificate is in `/etc/6dainas-os/gateway.d/tls`:

```sh
sudo openssl x509 -noout -fingerprint -sha256 -in /etc/6dainas-os/gateway.d/tls/self-signed.crt
```

To get rid of the warning, add that `.crt` file to the trusted certificates of your devices. The certificate is replaced about every two years.

**Your own.** Set both files (PEM). The gateway runs as the user `6dainas-gateway`, which must be able to read them. It picks up renewed files by itself.

```ini
HTTPSCert=/path/to/fullchain.pem
HTTPSKey=/path/to/privkey.pem
```

**Let's Encrypt.** For a NAS that has a public domain name and can be reached from the internet on port 80 or 443. By setting this you accept the [Let's Encrypt terms](https://letsencrypt.org/repository/). Other names and the IP address keep using the certificate above.

```ini
ACMEDomains=nas.example.com
ACMEEmail=you@example.com
```

## Settings

| Setting | Default | Meaning |
| --- | --- | --- |
| `HTTPS` | `false` | Turns HTTPS on |
| `HTTPSPort` | `443` | Port for HTTPS |
| `HTTPSCert`, `HTTPSKey` | empty | Your own certificate and key |
| `ACMEDomains` | empty | Domains for Let's Encrypt, separated by commas |
| `ACMEEmail` | empty | Contact address for Let's Encrypt |
| `HSTS` | `false` | Tells browsers to use only HTTPS for this host, for a year |

Turn `HSTS` on only if you open no apps over `http://`. It covers every port of the host name, so a browser that has seen it no longer opens an app at `http://nas.local:8096`. It also keeps working after you turn HTTPS off.

## Good to know

- Requests from the NAS itself are not redirected, so a reverse proxy or tunnel that runs on it can keep using HTTP. `/ping` and `/healthz` answer on both.
- Apps on their own ports are not covered; they keep the protocol they use today.
- If you turn HTTPS off again, clear the site's cookies in the browser. The secure session cookie isn't sent over HTTP, so downloads and images would not load.

## Health check

`GET /healthz` answers `200 {"status":"ok"}` when every core service responds and `503 {"status":"degraded"}` when one doesn't. A signed-in admin also gets the state of each service.
