.PHONY: server-dev server-down server-log web-install web-dev web-build typecheck api mobile-api mobile-strings mobile-icons android-build ios-build

server-dev:
	$(MAKE) -C server dev

server-down:
	$(MAKE) -C server dev-down

server-log:
	$(MAKE) -C server log

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

typecheck:
	cd server && go vet ./...
	cd web && npm run typecheck

# Regenerate server/docs/swagger.json, then the typed client in web/lib/api.
api:
	$(MAKE) -C server swagger
	cd web && npm run gen:api

# Regenerate the mobile API layer (Kotlin + Swift) from server/docs/swagger.json.
mobile-api:
	python3 scripts/gen_mobile_api.py

# Regenerate Android strings.xml and iOS Localizable.xcstrings from scripts/mobile-strings.json.
mobile-strings:
	python3 scripts/gen_mobile_strings.py

# Android Solar icons (ImageVectors) from the solar_icons font package; needs a JDK.
mobile-icons:
	python3 scripts/gen_solar_icons.py

android-build:
	cd android && ./gradlew :app:assembleDebug

ios-build:
	xcodebuild -project ios/Kairso.xcodeproj -scheme Kairso -destination 'generic/platform=iOS Simulator' build
