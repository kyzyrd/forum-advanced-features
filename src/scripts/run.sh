#!/bin/bash

# Ensure dependencies are installed
go mod tidy

# Build the application
go build -o bin/server ./cmd/server

# Run docker-compose
docker-compose -f docker/docker-compose.yml up --build -d