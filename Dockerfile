# Use the official Golang image as a base
FROM golang:1.24-alpine

# Set the current working directory inside the container
WORKDIR /app

# Copy go.mod and go.sum files to download dependencies
COPY go.mod go.sum ./

# Download all dependencies. Dependencies are cached if go.mod and go.sum files are not changed
RUN go mod download

# Copy the rest of the application source code
COPY . .

# Build the Go application
# The -o flag specifies the output file name (scheduler)
# The ./cmd/scheduler specifies the main package to build
RUN CGO_ENABLED=0 go build -o scheduler ./cmd/scheduler

# Expose any ports if your application listens on them (e.g., if it were a web server)
# EXPOSE 8080 

# Define the command to run the executable
CMD ["./scheduler"]
