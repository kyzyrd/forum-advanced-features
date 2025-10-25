   # --- STAGE 1: Builder ---
   # Use a specific Go version base image for compiling
   FROM golang:1.24.6-alpine AS builder

   # Install C dependencies required for Cgo (specifically for go-sqlite3)
   RUN apk --no-cache add libstdc++ 

   # Set the working directory inside the container
   WORKDIR /app
   
   # Copy the go.mod and go.sum files first to leverage Docker layer caching
   COPY src/go.mod src/go.sum ./
   
   # Download dependencies
   RUN go mod download
   
   # Copy the rest of the application source code
   COPY src/ ./

   # Build the application binary
   # -o forum: names the output file 'forum'
   # -ldflags -s -w: strips debug information for a smaller binary
   # ./cmd/server/main.go: should be the path to your main package
   RUN go build -o forum -ldflags="-s -w" ./cmd/server/main.go

   # --- STAGE 2: Runner (Minimal Image) ---
   # Use a minimal, clean image for running the final binary
   FROM alpine:latest

   # Set the working directory to where the final binary will reside
   WORKDIR /forum

   # Copy the compiled binary from the builder stage
   COPY --from=builder /app/forum .
   COPY --from=builder /app/assets ./assets

   # Expose the default HTTP port (80)
   EXPOSE 80

   # Command to run the application
   # Note: The command in the original script should be running this binary, which is now named 'forum'.
   CMD ["./forum"]