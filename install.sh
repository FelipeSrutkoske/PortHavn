#!/bin/sh
set -eu

REPO="${GATEWATCH_REPO:-FelipeSrutkoske/Havn}"
BINARY="gatewatch"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${VERSION:-latest}"

log() {
  printf '%s\n' "$*"
}

err() {
  printf 'erro: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "comando necessário não encontrado: $1"
}

detect_os() {
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$os" in
    linux) echo "linux" ;;
    darwin) echo "darwin" ;;
    *) err "sistema operacional não suportado: $os" ;;
  esac
}

detect_arch() {
  arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) err "arquitetura não suportada: $arch" ;;
  esac
}

sha256_check() {
  file="$1"
  checksums="$2"
  expected="$(awk -v f="$file" '{ gsub(/^\*/, "", $2); if ($2 == f) print $1 }' "$checksums")"
  [ -n "$expected" ] || err "checksum não encontrado para $file"

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    log "aviso: sha256sum/shasum não encontrado; pulando verificação de integridade"
    return 0
  fi

  [ "$expected" = "$actual" ] || err "checksum inválido para $file (esperado $expected, recebido $actual)"
}

main() {
  need_cmd curl
  need_cmd tar

  os="$(detect_os)"
  arch="$(detect_arch)"

  if [ "$VERSION" = "latest" ]; then
    tag="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
    [ -n "$tag" ] || err "não foi possível obter a última release de ${REPO}"
  else
    case "$VERSION" in
      v*) tag="$VERSION" ;;
      *) tag="v$VERSION" ;;
    esac
  fi

  ver="${tag#v}"
  archive="${BINARY}_${ver}_${os}_${arch}.tar.gz"
  base_url="https://github.com/${REPO}/releases/download/${tag}"

  tmpdir="$(mktemp -d)"
  trap 'rm -rf "$tmpdir"' EXIT INT TERM

  log "Baixando ${BINARY} ${tag} (${os}/${arch})..."
  curl -fsSL "${base_url}/${archive}" -o "${tmpdir}/${archive}"
  curl -fsSL "${base_url}/checksums.txt" -o "${tmpdir}/checksums.txt"

  (cd "$tmpdir" && sha256_check "$archive" "checksums.txt")

  tar -xzf "${tmpdir}/${archive}" -C "$tmpdir"
  [ -f "${tmpdir}/${BINARY}" ] || err "binário ${BINARY} não encontrado no archive"

  mkdir -p "$INSTALL_DIR"
  install -m 0755 "${tmpdir}/${BINARY}" "${INSTALL_DIR}/${BINARY}"

  log "Instalado em ${INSTALL_DIR}/${BINARY} (${tag})."
  case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *)
      log ""
      log "Aviso: ${INSTALL_DIR} não está no seu PATH."
      log "Adicione ao seu shell (~/.bashrc ou ~/.zshrc):"
      log "  export PATH=\"${INSTALL_DIR}:\$PATH\""
      ;;
  esac
}

main "$@"
