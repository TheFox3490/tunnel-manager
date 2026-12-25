#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ -x .local/go/bin/go ]; then
    export PATH="$PWD/.local/go/bin:$PATH" GOPATH="$PWD/.local/modules" GOCACHE="$PWD/.local/cache"
fi
if [ ! -x 'dist/Tunnel Manager.app/Contents/MacOS/TunnelManager' ]; then ./scripts/build-mac.sh; fi
echo 'Нажмите «Подключиться». Учебная фраза одноразового ключа — temporary-test-only'
echo 'Чтобы завершить проверку, нажмите ⌘Q или выберите «Выход» в меню значка.'
TUNNEL_MANAGER_MANUAL=1 go test -v -count=1 -timeout=0 -run '^TestLocalApp$' ./internal/tunnel
