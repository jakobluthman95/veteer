BIN ?= $(HOME)/.local/bin/vtr
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build install desktop desktop-dev desktop-app desktop-install desktop-dev-install bundle-cli

build:
	go build -ldflags "$(LDFLAGS)" -o vtr .

# The docs folder and its welcome doc are created by Veteer itself on first run.
install:
	mkdir -p $(dir $(BIN))
	go build -ldflags "$(LDFLAGS)" -o $(BIN) .
	@old="$(dir $(BIN))dgm"; if [ -f "$$old" ] && [ ! -L "$$old" ]; then ln -sf $(notdir $(BIN)) "$$old"; echo "$$old now starts $(notdir $(BIN))"; fi
	@echo "installed $(BIN) ($(VERSION))"

# The desktop app (Wails). Needs the wails3 CLI (go install
# github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0), Node 24 and pnpm.
desktop:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 build

desktop-dev:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 dev -config ./build/config.yml

# An .app bundle, so vtr review and the plan hook can start the app by its
# bundle id (or point VTR_DESKTOP_APP at it).
desktop-app:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 task darwin:package
	$(MAKE) bundle-cli APP=desktop/bin/Veteer.app

# The app carries vtr, so its first-run setup can install the command
# without a separate download. Universal (Apple silicon + Intel).
APP ?= desktop/bin/Veteer.app
bundle-cli:
	mkdir -p "$(APP)/Contents/Resources/bin"
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o /tmp/vtr-arm64 .
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o /tmp/vtr-amd64 .
	lipo -create -output "$(APP)/Contents/Resources/bin/vtr" /tmp/vtr-arm64 /tmp/vtr-amd64
	rm -f /tmp/vtr-arm64 /tmp/vtr-amd64
	ln -sf vtr "$(APP)/Contents/Resources/bin/dgm" # Dogumentor 0.8 and older look for dgm when they update
	codesign --force --sign - "$(APP)/Contents/Resources/bin/vtr"
	codesign --force --deep --sign - "$(APP)"

APP_DIR ?= $(HOME)/Applications

desktop-install: desktop-app
	mkdir -p "$(APP_DIR)"
	rm -rf "$(APP_DIR)/Veteer.app"
	cp -R desktop/bin/Veteer.app "$(APP_DIR)/Veteer.app"
	@echo "installed $(APP_DIR)/Veteer.app"

# A local build for development only: Safari's Web Inspector (right-click →
# Inspect) and the debug bridge (contrib/dev/debug.sh) are switched on.
# Releases never use these tags.
DEV_TAGS := devtools,vtrdebug

desktop-dev-install:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 task darwin:package EXTRA_TAGS=$(DEV_TAGS)
	$(MAKE) bundle-cli APP=desktop/bin/Veteer.app
	mkdir -p "$(APP_DIR)"
	rm -rf "$(APP_DIR)/Veteer.app"
	cp -R desktop/bin/Veteer.app "$(APP_DIR)/Veteer.app"
	@echo "installed $(APP_DIR)/Veteer.app (dev build: inspector and debug bridge on)"
