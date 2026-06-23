templ=$(HOME)/go/bin/templ

main: main.go templates/
	go mod tidy 
	go get
	$(templ) generate
	go build -o dist/CLI ./CLI/main.go
	go build -o dist/BetterOrg
# 	cd dist && python -m http.server 8765

dev: main
	cd dist && ./BetterOrg
	
# dev: main.go style/ templates/ public/
# 	go install
# 	python devserver.py --port 8765 --build-cmd "make build_dev"
