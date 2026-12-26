BIN := nt
PREFIX ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/w4jnl/nt/internal/cli.Version=$(VERSION)

.PHONY: build install test vet fmt brand e2e nt-universal mac-editor mac-project mac-build mac-test mac-run mac-release ios-core ios-libgit2 ios-project ios-build ios-test ios-ssh-test ios-voice ios-device ios-testflight

build:
	CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o bin/$(BIN) ./cmd/$(BIN)

# A new file renamed over the old one, never a copy into it: macOS kills a binary whose pages
# change under a cached code signature (exit 137), and the sync job runs this one.
install: build
	mkdir -p $(PREFIX)/bin
	cp bin/$(BIN) $(PREFIX)/bin/.$(BIN).new
	mv -f $(PREFIX)/bin/.$(BIN).new $(PREFIX)/bin/$(BIN)

test:
	go test -timeout 120s ./...

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal ./skills ./mobile

# The brand SVGs and render pages come from one geometry (assets/brand/gen.py, needs fontTools
# and brotli); render-hero.sh turns them into the PNGs (headless Chrome, rsvg-convert).
brand:
	python3 assets/brand/gen.py
	assets/brand/render-hero.sh

# End-to-end suites against a bare repository and isolated tmux servers (phase 1 onwards).
e2e: build
	@if [ -x scripts/e2e/run-all.sh ]; then scripts/e2e/run-all.sh; else echo "no e2e suites yet"; fi

# nt for Mac (app/macos, docs/design.md phase 6). The Xcode project is generated from
# app/macos/project.yml (brew install xcodegen). The app bundles a universal nt built from this
# tree, and the editor page in app/macos/Nt/Resources/editor, which mac-editor rebuilds (Node)
# after a change under app/macos/editor/src; the built page is committed.
MAC := app/macos
MAC_XCODEBUILD = cd $(MAC) && xcodebuild -project Nt.xcodeproj -scheme Nt -configuration Debug -destination 'platform=macOS,arch=arm64' -derivedDataPath build/DerivedData

nt-universal:
	mkdir -p $(MAC)/build
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags '$(LDFLAGS)' -o $(MAC)/build/nt-arm64 ./cmd/$(BIN)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags '$(LDFLAGS)' -o $(MAC)/build/nt-amd64 ./cmd/$(BIN)
	lipo -create -output $(MAC)/build/nt $(MAC)/build/nt-arm64 $(MAC)/build/nt-amd64

mac-editor:
	cd $(MAC)/editor && npm ci --no-fund --no-audit && npm test && npm run build

mac-project: nt-universal
	@[ -f $(MAC)/Local.xcconfig ] || printf 'NT_TEAM_ID =\n' > $(MAC)/Local.xcconfig
	cd $(MAC) && xcodegen generate --quiet

mac-build: mac-project
	$(MAC_XCODEBUILD) build -quiet

mac-test: mac-project
	$(MAC_XCODEBUILD) test -quiet

mac-run: mac-build
	open $(MAC)/build/DerivedData/Build/Products/Debug/nt.app

# nt for iPhone and iPad (app/ios, docs/design.md §9). ios-core builds the phone's nt, the
# mobile package, into NtCore.xcframework with gomobile (go install
# golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest); ios-libgit2
# builds its git, libgit2 with ssh, into Git2.xcframework (scripts/ios-libgit2.sh, cmake).
# ios-project builds either when it is missing. The simulator build and tests are signed ad hoc,
# so the Keychain, which holds the phone's key, has the entitlement it asks for.
IOS := app/ios
GOMOBILE ?= $(shell command -v gomobile || echo $(HOME)/go/bin/gomobile)
# the released version the App Store shows: 0.9.10
IOS_VERSION ?= $(patsubst v%,%,$(shell git describe --tags --abbrev=0 2>/dev/null))
IOS_SIM ?= platform=iOS Simulator,name=iPhone 17
IOS_XCODEBUILD = cd $(IOS) && xcodebuild -project Nt.xcodeproj -scheme Nt -configuration Debug -derivedDataPath build/DerivedData $(if $(IOS_VERSION),MARKETING_VERSION=$(IOS_VERSION))
# The App Store Connect API key in app/ios/Local.xcconfig (NT_ASC_KEY_ID, NT_ASC_ISSUER_ID) signs in
# for signing and uploads in place of Xcode's account; without one, Xcode's account is used.
ios_conf = $(shell sed -n 's/^$(1)[[:space:]]*=[[:space:]]*//p' $(IOS)/Local.xcconfig 2>/dev/null)
IOS_ASC_KEY_ID ?= $(call ios_conf,NT_ASC_KEY_ID)
IOS_ASC_ISSUER_ID ?= $(call ios_conf,NT_ASC_ISSUER_ID)
IOS_ASC_AUTH = $(if $(IOS_ASC_KEY_ID),-authenticationKeyPath '$(HOME)/.appstoreconnect/private_keys/AuthKey_$(IOS_ASC_KEY_ID).p8' -authenticationKeyID $(IOS_ASC_KEY_ID) -authenticationKeyIssuerID $(IOS_ASC_ISSUER_ID))

ios-core:
	@[ -x "$(GOMOBILE)" ] || { echo "gomobile: go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest" >&2; exit 1; }
	mkdir -p $(IOS)/build
	PATH="$(dir $(GOMOBILE)):$$PATH" $(GOMOBILE) bind -target=ios,iossimulator -iosversion=26.0 -ldflags '$(LDFLAGS) -X github.com/w4jnl/nt/mobile.version=$(VERSION)' -o $(IOS)/build/NtCore.xcframework ./mobile

ios-libgit2:
	scripts/ios-libgit2.sh

ios-project:
	@[ -d $(IOS)/build/NtCore.xcframework ] || $(MAKE) ios-core
	@[ -d $(IOS)/build/Git2.xcframework ] || $(MAKE) ios-libgit2
	@[ -f $(IOS)/Local.xcconfig ] || printf 'NT_TEAM_ID =\n' > $(IOS)/Local.xcconfig
	cd $(IOS) && xcodegen generate --quiet

ios-build: ios-project
	$(IOS_XCODEBUILD) -destination '$(IOS_SIM)' build CODE_SIGN_IDENTITY=- -quiet

ios-test: ios-project
	$(IOS_XCODEBUILD) -destination '$(IOS_SIM)' test CODE_SIGN_IDENTITY=- -collect-test-diagnostics never -quiet

# The phone's ssh in the simulator, against a throwaway sshd on 127.0.0.1 (scripts/ios-ssh-test.sh).
ios-ssh-test: ios-project
	IOS_SIM='$(IOS_SIM)' scripts/ios-ssh-test.sh

# The phone's speech to words (app/ios/Nt/Voice) on the Mac, which has the speech models the
# simulator lacks: a sentence each in English, Dutch and Slovak, spoken by say and played to it
# as the microphone would be (scripts/ios-voice.swift).
ios-voice:
	@mkdir -p $(IOS)/build/voice
	say -v Samantha -o $(IOS)/build/voice/en.aiff "Called the internet provider about the static address. They need the serial number of the router."
	say -v Xander -o $(IOS)/build/voice/nl.aiff "Ik heb de provider gebeld over het vaste adres. Ze hebben het serienummer van de router nodig."
	say -v Laura -o $(IOS)/build/voice/sk.aiff "Volal som poskytovateľovi kvôli pevnej adrese. Potrebujú sériové číslo routera."
	swiftc -parse-as-library -target $(shell uname -m)-apple-macos26.0 -swift-version 6 -o $(IOS)/build/voice/check $(IOS)/Nt/Voice/Listener.swift scripts/ios-voice.swift
	$(IOS)/build/voice/check $(IOS)/build/voice

# Build, install and launch on the iPhone or iPad (unlocked; on a cable, or on Wi-Fi once
# paired), signed with Local.xcconfig's team. The first device devicectl lists as reachable is
# taken; IOS_DEVICE=<udid> picks one.
ios-device: ios-project
	@udid=$(IOS_DEVICE); [ -n "$$udid" ] || udid=$$(xcrun devicectl list devices 2>/dev/null | grep -v simulated | grep -E ' connected | available \(paired\) ' | grep -oE '[0-9A-F]{8}-[0-9A-F]{16}' | head -1); \
	[ -n "$$udid" ] || { echo "ios-device: no iPhone or iPad reachable: unlock it, on a cable or on the same Wi-Fi" >&2; exit 1; }; \
	xcrun devicectl list devices 2>/dev/null | grep "$$udid" | grep -qE ' connected | available \(paired\) ' || { \
	  echo "ios-device: $$udid is not reachable: wake and unlock it and connect it with a cable (Trust this computer); xcrun devicectl list devices shows it as connected once it is" >&2; exit 1; }; \
	$(IOS_XCODEBUILD) -destination "id=$$udid" -allowProvisioningUpdates -allowProvisioningDeviceRegistration $(IOS_ASC_AUTH) build -quiet && \
	xcrun devicectl device install app --device "$$udid" build/DerivedData/Build/Products/Debug-iphoneos/nt.app >/dev/null && \
	xcrun devicectl device process launch --terminate-existing --device "$$udid" nl.w4j.nt.ios >/dev/null && echo "ios-device: installed and launched on $$udid"

# TestFlight: nt for the phone built afresh, a Release archive, exported for App Store Connect and
# uploaded (ExportOptions.plist; Xcode raises the build number when the one in project.yml is
# taken). The app's record for nl.w4j.nt.ios must exist in App Store Connect.
ios-testflight: ios-core ios-project
	@[ -n "$(IOS_VERSION)" ] || { echo "ios-testflight: no release tag here: git fetch --tags" >&2; exit 1; }
	@echo "ios-testflight: archiving and uploading $(IOS) (the key's ids stay out of the log)"
	@cd $(IOS) && rm -rf build/Nt.xcarchive build/export && \
	xcodebuild -project Nt.xcodeproj -scheme Nt -configuration Release -destination 'generic/platform=iOS' -derivedDataPath build/DerivedData -archivePath build/Nt.xcarchive -allowProvisioningUpdates MARKETING_VERSION=$(IOS_VERSION) $(IOS_ASC_AUTH) archive -quiet && \
	xcodebuild -exportArchive -archivePath build/Nt.xcarchive -exportOptionsPlist ExportOptions.plist -exportPath build/export -allowProvisioningUpdates $(IOS_ASC_AUTH)

# nt for Mac for a release, V=0.5.1: signed with the Developer ID, notarized, stapled, and the
# DMG that carries it, in app/macos/build/release (scripts/mac-release.sh; release.sh runs it).
mac-release:
	@[ -n "$(V)" ] || { echo "make mac-release V=<version>, e.g. V=0.5.1" >&2; exit 2; }
	scripts/mac-release.sh $(V)
