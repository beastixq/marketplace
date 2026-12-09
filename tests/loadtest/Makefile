PROJECT ?= marketplace
PROFILE ?= catalog-cart-stable
BASE_URL ?= http://nginx
COUNT ?= 20

.PHONY: help load-catalog load-cart load-mixed load-buyer-api prepare-buyers

help:
	@echo 'load-catalog    Read only: catalog GET requests'
	@echo 'load-cart       Cart mutation cycle'
	@echo 'load-mixed      Catalog reads and cart mutations (80/20 VUs)'
	@echo 'load-buyer-api  Full JSON API buyer journey (creates orders)'
	@echo 'prepare-buyers  Create missing load buyers (COUNT=20)'
	@echo 'Options: PROJECT=marketplace PROFILE=catalog-cart-stable BASE_URL=http://nginx'

load-catalog: MODE = catalog-read
load-cart: MODE = cart-write
load-mixed: MODE = mixed
load-buyer-api: MODE = json-api

load-catalog load-cart load-mixed load-buyer-api:
	python3 -B run.py live --project "$(PROJECT)" --mode "$(MODE)" \
		--profile "profiles/$(PROFILE).json" --base-url "$(BASE_URL)"

prepare-buyers:
	python3 -B run.py prepare-live --project "$(PROJECT)" --count "$(COUNT)"
