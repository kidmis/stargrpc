# Starlink GPS to NMEA (stargps2nmea)

The utility is written in Go and uses a Starlink antenna as a fully functional external GPS sensor for a drone. It connects to the Starlink terminal (via gRPC), reads the coordinates and the status of the built-in GPS, packages them into standard text NMEA sentences (`$GNGGA`, `$GNRMC`, `$GNGSA`), and sends them over UDP.

## Build (Ubuntu/Debian)

### 1. Installing Go
```
sudo apt update
sudo apt install golang -y
```

### 2. Project Setup
```
mkdir -p ~/nmea
cd ~/nmea
```

### 3. Downloading Dependencies
```
go mod init main.go
go mod tidy
```

### 4. Compilation and Installation
```
go build -o stargps2nmea main.go
```

## Launch Parameters (help)
`stargps2nmea` utility — Starlink GPS data to NMEA (UDP) translator

```
Starlink network parameters (data source):
  --grpc-ip      Starlink antenna IP address (default: 192.168.100.1)
  --grpc-port    Starlink antenna gRPC port (default: 9200)

Flight controller network parameters (NMEA destination):
  --ip           Destination UDP IP address (default: 127.0.0.1)
  --port         Destination UDP port (default: 25100)

Diagnostic parameters:
  --info         Output device hardware info (get_device_info)
  --location     Output exact coordinates once (get_location)
  --status       Output full connection status once (get_status)
  --verbose      Output generated NMEA sentences to the console in real-time
```
