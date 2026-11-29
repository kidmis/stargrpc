# Starlink GPS to NMEA (stargps2nmea)

The utility is written in Go and uses a Starlink antenna as a fully functional external GPS module for a drone. It connects to the Starlink terminal (via gRPC), reads the coordinates and the status of the built-in GPS, packages them into standard text NMEA sentences (`$GNGGA`, `$GNRMC`, `$GNGSA`), and sends them over UDP on specified IP/Port or directly to serial port.

## Build from source (Ubuntu/Debian)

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
`go build -o stargps2nmea main.go`


## Deploy on device (e.g. Raspberry OS)

### 1. Enable UART on Raspberry
`echo 'dtoverlay=uart5' | sudo tee -a /boot/firmware/config.txt >/dev/null`

### 2. Upload binary file to correct directory
```
scp X:\path\to\stargps2nmea-linux-arm64 IP-ADDRESS:~/stargps2nmea
sudo mv stargps2nmea /usr/local/bin/
```

### 3. Prepare SystemD service
```
sudo tee /etc/systemd/system/stargps.service > /dev/null << EOF
[Unit]
Description=Starlink GPS to NMEA Serial Bridge
After=network.target

[Service]
Type=simple
User=user
WorkingDirectory=/home/tanchykpi
ExecStart=/usr/local/bin/stargps2nmea --serial-port /dev/ttyAMA5
Restart=always
RestartSec=5
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable stargps.service
sudo systemctl start stargps.service
```
### 4. On Flight Controller change the following patrameter and reboot controller
`GPS1_TYPE = 5 (NMEA)`

## Launch Parameters (help)
`stargps2nmea` utility — Starlink GPS data to NMEA (UDP) translator
```
Starlink network parameters (data source):
  --grpc-ip      Starlink antenna IP address (default: 192.168.100.1)
  --grpc-port    Starlink antenna gRPC port (default: 9200)

Flight controller network parameters (NMEA destination):
  --ip           Destination UDP IP address
  --port         Destination UDP port

Serial port parameters (NMEA destination):
  --serial-port  Serial port device (e.g. COM3 or /dev/ttyUSB0)
  --baud         Serial port baud rate (default: 115200)

Diagnostic parameters:
  --info         Output device hardware info (get_device_info)
  --location     Output exact coordinates once (get_location)
  --status       Output full connection status once (get_status)
  --verbose      Output generated NMEA sentences to the console in real-time
```
