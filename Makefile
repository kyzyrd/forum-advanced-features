run:
	docker-compose -f src/docker/docker-compose.yml up --build

down:
	docker-compose -f src/docker/docker-compose.yml down
