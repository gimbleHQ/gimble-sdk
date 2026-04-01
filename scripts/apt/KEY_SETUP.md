# APT signing key setup

Create a dedicated signing key for your APT repo and add the required GitHub secrets.

## 1) Generate a GPG key (local machine)

```bash
gpg --full-generate-key
```

Use RSA 4096 and set a passphrase.

## 2) Get your key ID / fingerprint

```bash
gpg --list-secret-keys --keyid-format LONG
```

Use the long key ID or full fingerprint as `APT_GPG_KEY_ID`.

## 3) Export private key and base64 encode

```bash
gpg --armor --export-secret-keys <KEY_ID> | base64 | tr -d '\n'
```

Store this value as `APT_GPG_PRIVATE_KEY_B64`.

## 4) Set GitHub repository secrets

In https://github.com/RN0H/gimble_trace/settings/secrets/actions add:

- `APT_GPG_PRIVATE_KEY_B64`
- `APT_GPG_KEY_ID`
- `APT_GPG_PASSPHRASE`

## 5) Publish

Tag and push:

```bash
git tag v0.1.0
git push origin v0.1.0
```

The `Publish APT Repository` workflow will build, sign, and publish to `gh-pages`.

## 6) Install from APT (users)

```bash
curl -fsSL https://RN0H.github.io/gimble_trace/gimble-ros-archive-keyring.gpg \
  | sudo tee /usr/share/keyrings/gimble-ros-archive-keyring.gpg >/dev/null

echo "deb [signed-by=/usr/share/keyrings/gimble-ros-archive-keyring.gpg] https://RN0H.github.io/gimble_trace stable main" \
  | sudo tee /etc/apt/sources.list.d/gimble-ros.list

sudo apt update
sudo apt install gimble-ros
```
