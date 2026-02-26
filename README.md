# DynamoDB Job Scheduler Stress Test

This project provides a comprehensive setup to stress test a distributed job scheduler implemented in Go, leveraging DynamoDB Local, Ginkgo, Gomega, and Gmeasure. The goal is to simulate concurrent access patterns to a DynamoDB-backed job queue and observe the system's behavior under load and contention.

## Goal

The primary goal of this project is to:
- Implement a basic distributed job scheduler in Go that uses Amazon DynamoDB for task persistence and optimistic locking.
- Demonstrate best practices for handling concurrency and contention in DynamoDB, particularly for job claiming.
- Provide a robust stress testing framework using Ginkgo, Gomega, and Gmeasure to verify the scheduler's resilience and correctness under various load conditions.
- Measure key performance indicators such as task claim latency and DynamoDB consumed capacity (Write Capacity Units - WCU, Read Capacity Units - RCU).

## Scope

This project includes the following components:

-   **Go Application (`cmd/scheduler/main.go`):** A worker application that continuously creates and attempts to claim tasks from a DynamoDB table. It utilizes optimistic locking to ensure that only one worker successfully claims a task.
-   **DynamoDB Repository (`internal/repository/task.go`):** Contains the data structures and functions for interacting with DynamoDB, including `CreateTask`, `GetTask`, `ClaimTask`, and `UpdateWithRetry`. It's designed to be easily testable.
-   **`Dockerfile`:** Defines how to build the Go worker application into a Docker image.
-   **`docker-compose.yml`:** Orchestrates the setup, including:
    -   A DynamoDB Local container for a local, isolated database environment.
    -   Multiple instances of the Go scheduler worker (e.g., `scheduler-alpha`, `scheduler-bravo`, `scheduler-charlie`) to simulate a distributed environment.
    *Note: Although the file is named `docker-compose.yml`, it is intended to be used with `podman-compose`.*
-   **`Makefile`:** Provides convenient commands for building, formatting, linting, and testing the Go project.
-   **Ginkgo Stress Tests (`stress_test/`):** A suite of behavior-driven development (BDD) style tests using Ginkgo and Gomega, enhanced with Gmeasure for performance measurements. These tests specifically focus on:
    -   Verifying optimistic locking: ensuring only one worker successfully claims a task among many contenders.
    -   Measuring DynamoDB resource consumption (WCU/RCU) for critical operations.

## How to Run the Stress Tests

Follow these steps to set up and run the stress tests:

1.  **Prerequisites:**
    *   Podman installed.
    *   Podman Compose installed (`pip install podman-compose`).
    *   Go (version 1.21 or later) installed.
    *   Ginkgo CLI installed: `go install github.com/onsi/ginkgo/v2/ginkgo@latest`

2.  **Clone the Repository (if applicable) and Navigate:**
    ```bash
    # If this were a repository, you would clone it first
    # cd dynamostress # Or your project directory
    ```

3.  **Build the Go Application and Dependencies:**
    First, ensure all Go modules are downloaded and the application is built.
    ```bash
    make build;make fmt;make lint
    ```

4.  **Build the Container Image (using Podman):**
    ```bash
    make podman-build
    ```
    This will build the `dynamostress-scheduler` image locally using Podman.

5.  **Start DynamoDB Local and Worker Instances (using Podman Compose):**
    Use Podman Compose to bring up the DynamoDB Local database and the worker applications. The `dbPath .` in the `docker-compose.yml` ensures data persistence across restarts within the `dynamodb_data` volume.
    ```bash
    make podman-compose-up
    ```
    This command will build and start the services defined in `docker-compose.yml` using Podman.

5.  **Run the Ginkgo Stress Tests:**
    Execute the stress tests against your locally running DynamoDB instance. These tests will verify the optimistic locking mechanism and measure performance.
    ```bash
    make test
    ```
    The tests will output detailed results, including success/conflict counts and Gmeasure reports.

7.  **View Real-time Worker Logs (Optional):**
    To see the scheduler instances creating and claiming tasks in real-time, you can view their logs:
    ```bash
    make podman-compose-logs
    ```
    Press `Ctrl+C` to exit the log view.

8.  **Experiment with Worker Scaling (Optional):**
    You can dynamically scale the number of worker instances to observe how the system behaves under different levels of concurrency. For example, to scale to 5 instances of each scheduler:
    ```bash
    # Note: podman-compose scale command works differently than docker-compose scale.
    # You might need to edit docker-compose.yml or use a loop.
    # For a simple scale-up:
    # podman-compose up -d --scale scheduler-alpha=5 scheduler-bravo=5 scheduler-charlie=5
    # The above line might not work directly with podman-compose in all versions.
    # You might need to manually adjust the replica count in the docker-compose.yml for podman-compose.
    # Alternatively, you can use `podman generate systemd` and scale with systemd.
    # For this project, you can modify the `podman-compose-up` target in the Makefile
    # to include the `--scale` flag if your podman-compose version supports it:
    # @podman-compose up --build -d --scale scheduler-alpha=5 --scale scheduler-bravo=5 --scale scheduler-charlie=5

    # Example for podman-compose v1.0.3 and higher which supports --scale:
    make podman-compose-up scale-alpha=5 scale-bravo=5 scale-charlie=5
    ```
    This command will update the number of running containers for each service. You can run `make test` again after scaling to see the impact.

9.  **Clean Up:**
    When you are finished, stop and remove all Podman Compose services, networks, and volumes (including persistent DynamoDB data):
    ```bash
    make clean
    ```
    This command also cleans up Go build artifacts.
