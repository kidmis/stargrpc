package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/jhump/protoreflect/desc"
	"github.com/jhump/protoreflect/dynamic"
	"github.com/jhump/protoreflect/grpcreflect"
	"go.bug.st/serial"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
)

// decimalToNmea converts decimal degrees to NMEA format (DDMM.MMMMM / DDDMM.MMMMM)
func decimalToNmea(val float64, isLat bool) (string, string) {
	sign := ""
	if val < 0 {
		val = -val
		if isLat {
			sign = "S"
		} else {
			sign = "W"
		}
	} else {
		if isLat {
			sign = "N"
		} else {
			sign = "E"
		}
	}

	degrees := int(val)
	minutes := (val - float64(degrees)) * 60.0

	if isLat {
		return fmt.Sprintf("%02d%08.5f", degrees, minutes), sign
	}
	return fmt.Sprintf("%03d%08.5f", degrees, minutes), sign
}

// calculateNmeaChecksum calculates the mandatory checksum (XOR) for an NMEA sentence
func calculateNmeaChecksum(sentence string) string {
	var crc byte
	for i := 0; i < len(sentence); i++ {
		crc ^= sentence[i]
	}
	return fmt.Sprintf("%02X", crc)
}

// printDynamicMessage recursively outputs the contents of a protobuf message (for debugging)
func printDynamicMessage(msg *dynamic.Message, prefix string) {
	if msg == nil {
		return
	}
	for _, fd := range msg.GetKnownFields() {
		val := msg.GetField(fd)
		if fd.IsRepeated() {
			slice, ok := val.([]interface{})
			if ok && len(slice) > 0 {
				fmt.Printf("%s%s: [ %d elements ]\n", prefix, fd.GetName(), len(slice))
				for i, item := range slice {
					if subMsg, ok := item.(*dynamic.Message); ok {
						if subMsg != nil {
							fmt.Printf("%s  [%d]:\n", prefix, i)
							printDynamicMessage(subMsg, prefix+"    ")
						}
					} else {
						fmt.Printf("%s  [%d]: %v\n", prefix, i, item)
					}
				}
			}
			continue
		}
		if subMsg, ok := val.(*dynamic.Message); ok {
			if subMsg != nil {
				fmt.Printf("%s%s:\n", prefix, fd.GetName())
				printDynamicMessage(subMsg, prefix+"  ")
			}
		} else {
			fmt.Printf("%s%s: %v\n", prefix, fd.GetName(), val)
		}
	}
}

// executeOneOffQuery executes a one-off diagnostic query to the terminal
func executeOneOffQuery(conn *grpc.ClientConn, serviceDesc *desc.ServiceDescriptor, fieldName, title string) {
	methodDesc := serviceDesc.FindMethodByName("Handle")
	reqMsg := dynamic.NewMessage(methodDesc.GetInputType())
	fd := reqMsg.GetMessageDescriptor().FindFieldByName(fieldName)
	if fd == nil {
		fmt.Printf("Error: query '%s' is not supported by this terminal.\n", fieldName)
		return
	}
	reqMsg.SetField(fd, dynamic.NewMessage(fd.GetMessageType()))
	respMsg := dynamic.NewMessage(methodDesc.GetOutputType())
	
	err := conn.Invoke(context.Background(), "/SpaceX.API.Device.Device/Handle", reqMsg, respMsg)
	if err != nil {
		fmt.Println("Error making gRPC request to Starlink:", err)
		return
	}
	fmt.Printf("========== %s ==========\n", title)
	printDynamicMessage(respMsg, "")
	fmt.Println("==========================================")
}

func main() {
	// Customize help output (--help) without using the automatic PrintDefaults
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "stargps2nmea utility — Starlink GPS data to NMEA (UDP) translator\n\n")
		fmt.Fprintf(os.Stderr, "Starlink network parameters (data source):\n")
		fmt.Fprintf(os.Stderr, "  --grpc-ip      Starlink antenna IP address (default: 192.168.100.1)\n")
		fmt.Fprintf(os.Stderr, "  --grpc-port    Starlink antenna gRPC port (default: 9200)\n\n")
		fmt.Fprintf(os.Stderr, "Flight controller network parameters (NMEA destination):\n")
		fmt.Fprintf(os.Stderr, "  --ip           Destination UDP IP address\n")
		fmt.Fprintf(os.Stderr, "  --port         Destination UDP port\n\n")
		fmt.Fprintf(os.Stderr, "Serial port parameters (NMEA destination):\n")
		fmt.Fprintf(os.Stderr, "  --serial-port  Serial port device (e.g. COM3 or /dev/ttyUSB0)\n")
		fmt.Fprintf(os.Stderr, "  --baud         Serial port baud rate (default: 115200)\n\n")
		fmt.Fprintf(os.Stderr, "Diagnostic parameters:\n")
		fmt.Fprintf(os.Stderr, "  --info         Output device hardware info (get_device_info)\n")
		fmt.Fprintf(os.Stderr, "  --location     Output exact coordinates once (get_location)\n")
		fmt.Fprintf(os.Stderr, "  --status       Output full connection status once (get_status)\n")
		fmt.Fprintf(os.Stderr, "  --verbose      Output generated NMEA sentences to the console in real-time\n")
	}

	// Read command line arguments
	grpcIpPtr := flag.String("grpc-ip", "192.168.100.1", "")
	grpcPortPtr := flag.Int("grpc-port", 9200, "")
	ipPtr := flag.String("ip", "", "")
	portPtr := flag.Int("port", 0, "")
	serialPortPtr := flag.String("serial-port", "", "")
	baudPtr := flag.Int("baud", 115200, "")

	infoPtr := flag.Bool("info", false, "")
	locationPtr := flag.Bool("location", false, "")
	statusPtr := flag.Bool("status", false, "")
	verbosePtr := flag.Bool("verbose", false, "")
	
	flag.Parse()

	// Connect to Starlink
	grpcAddr := fmt.Sprintf("%s:%d", *grpcIpPtr, *grpcPortPtr)
	conn, err := grpc.Dial(grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Printf("Error connecting to Starlink at %s: %v\n", grpcAddr, err)
		return
	}
	defer conn.Close()

	refClient := grpcreflect.NewClientV1Alpha(context.Background(), grpc_reflection_v1alpha.NewServerReflectionClient(conn))
	serviceDesc, err := refClient.ResolveService("SpaceX.API.Device.Device")
	if err != nil {
		fmt.Println("Error resolving Starlink services:", err)
		return
	}

	// Process one-off service commands
	if *infoPtr {
		executeOneOffQuery(conn, serviceDesc, "get_device_info", "Starlink Device Info")
		return
	}
	if *locationPtr {
		executeOneOffQuery(conn, serviceDesc, "get_location", "Starlink Location")
		return
	}
	if *statusPtr {
		executeOneOffQuery(conn, serviceDesc, "get_status", "Current Terminal Status")
		return
	}

	// Prepare for continuous transmission
	methodDesc := serviceDesc.FindMethodByName("Handle")
	
	var connUDP *net.UDPConn
	if *ipPtr != "" && *portPtr != 0 {
		targetAddr := fmt.Sprintf("%s:%d", *ipPtr, *portPtr)
		addr, err := net.ResolveUDPAddr("udp", targetAddr)
		if err != nil {
			fmt.Printf("Invalid destination UDP address: %v\n", err)
			return
		}
		connUDP, err = net.DialUDP("udp", nil, addr)
		if err != nil {
			fmt.Println("Error opening UDP socket:", err)
			return
		}
		defer connUDP.Close()
	}

	var serialPort serial.Port
	if *serialPortPtr != "" {
		mode := &serial.Mode{
			BaudRate: *baudPtr,
		}
		var err error
		serialPort, err = serial.Open(*serialPortPtr, mode)
		if err != nil {
			fmt.Printf("Error opening serial port %s: %v\n", *serialPortPtr, err)
			return
		}
		defer serialPort.Close()
	}

	if connUDP == nil && serialPort == nil {
		fmt.Println("Error: No destination specified (--ip/--port or --serial-port required)")
		return
	}

	if *verbosePtr {
		dest := ""
		if *ipPtr != "" {
			dest += fmt.Sprintf("UDP:%s:%d ", *ipPtr, *portPtr)
		}
		if *serialPortPtr != "" {
			dest += fmt.Sprintf("Serial:%s ", *serialPortPtr)
		}
		fmt.Printf("NMEA GPS data transmission started.\nSource: %s -> Destination: %s\n", grpcAddr, dest)
	}

	// Main loop for polling and sending
	for {
		var gpsSats byte = 0
		var gpsValid bool = false
		
		// Status request (to get the number of satellites and validity)
		reqStatusMsg := dynamic.NewMessage(methodDesc.GetInputType())
		statusDesc := reqStatusMsg.GetMessageDescriptor().FindFieldByName("get_status")
		reqStatusMsg.SetField(statusDesc, dynamic.NewMessage(statusDesc.GetMessageType()))
		respStatusMsg := dynamic.NewMessage(methodDesc.GetOutputType())
		
		if errStatus := conn.Invoke(context.Background(), "/SpaceX.API.Device.Device/Handle", reqStatusMsg, respStatusMsg); errStatus == nil {
			dishStatusDesc := respStatusMsg.GetMessageDescriptor().FindFieldByName("dish_get_status")
			if dishStatusDesc != nil && respStatusMsg.GetField(dishStatusDesc) != nil {
				dishStatus := respStatusMsg.GetField(dishStatusDesc).(*dynamic.Message)
				
				gpsStatsDesc := dishStatus.GetMessageDescriptor().FindFieldByName("gps_stats")
				if gpsStatsDesc != nil && dishStatus.GetField(gpsStatsDesc) != nil {
					gpsStats := dishStatus.GetField(gpsStatsDesc).(*dynamic.Message)
					
					if validDesc := gpsStats.GetMessageDescriptor().FindFieldByName("gps_valid"); validDesc != nil {
						if v, ok := gpsStats.GetField(validDesc).(bool); ok {
							gpsValid = v
						}
					}
					if satsDesc := gpsStats.GetMessageDescriptor().FindFieldByName("gps_sats"); satsDesc != nil {
						val := gpsStats.GetField(satsDesc)
						if i32, ok := val.(int32); ok {
							gpsSats = byte(i32)
						} else if u32, ok := val.(uint32); ok {
							gpsSats = byte(u32)
						}
					}
				}
			}
		}

		// Coordinates request (get_location)
		reqMsg := dynamic.NewMessage(methodDesc.GetInputType())
		locDesc := reqMsg.GetMessageDescriptor().FindFieldByName("get_location")
		reqMsg.SetField(locDesc, dynamic.NewMessage(locDesc.GetMessageType()))
		respMsg := dynamic.NewMessage(methodDesc.GetOutputType())
		
		err = conn.Invoke(context.Background(), "/SpaceX.API.Device.Device/Handle", reqMsg, respMsg)
		
		if err == nil {
			locField := respMsg.GetField(respMsg.GetMessageDescriptor().FindFieldByName("get_location"))
			if locField != nil && locField.(*dynamic.Message) != nil {
				llaDesc := locField.(*dynamic.Message).GetMessageDescriptor().FindFieldByName("lla")
				if llaDesc != nil && locField.(*dynamic.Message).GetField(llaDesc) != nil {
					lla := locField.(*dynamic.Message).GetField(llaDesc).(*dynamic.Message)
					
					lat := lla.GetField(lla.GetMessageDescriptor().FindFieldByName("lat")).(float64)
					lon := lla.GetField(lla.GetMessageDescriptor().FindFieldByName("lon")).(float64)
					
					alt := 0.0
					if altFieldDesc := lla.GetMessageDescriptor().FindFieldByName("alt"); altFieldDesc != nil && lla.GetField(altFieldDesc) != nil {
						alt = lla.GetField(altFieldDesc).(float64)
					}

					// Format data for NMEA
					utcNow := time.Now().UTC()
					timeStr := utcNow.Format("150405.00") // HHMMSS.SS
					dateStr := utcNow.Format("020106")    // DDMMYY

					nmeaLat, latSign := decimalToNmea(lat, true)
					nmeaLon, lonSign := decimalToNmea(lon, false)

					fixQuality := "0" // 0 = No Fix, 1 = GPS Fix (GGA)
					rmcStatus := "V"  // V = Invalid, A = Valid (RMC)
					gsaFix := "1"     // 1 = No Fix, 3 = 3D Fix (GSA)
					
					pdop, hdop, vdop := "99.9", "99.9", "99.9"

					if gpsValid {
						fixQuality = "1"
						rmcStatus = "A"
						gsaFix = "3"
						pdop, hdop, vdop = "1.2", "1.0", "1.0"
					}

					// Generate NMEA sentences
					ggaBody := fmt.Sprintf("GNGGA,%s,%s,%s,%s,%s,%s,%02d,%.1f,%.1f,M,0.0,M,,", 
						timeStr, nmeaLat, latSign, nmeaLon, lonSign, fixQuality, gpsSats, 1.0, alt)
					ggaSentence := fmt.Sprintf("$%s*%s\r\n", ggaBody, calculateNmeaChecksum(ggaBody))

					rmcBody := fmt.Sprintf("GNRMC,%s,%s,%s,%s,%s,%s,0.0,0.0,%s,,,A", 
						timeStr, rmcStatus, nmeaLat, latSign, nmeaLon, lonSign, dateStr)
					rmcSentence := fmt.Sprintf("$%s*%s\r\n", rmcBody, calculateNmeaChecksum(rmcBody))

					gsaBody := fmt.Sprintf("GNGSA,A,%s,,,,,,,,,,,,%s,%s,%s", gsaFix, pdop, hdop, vdop)
					gsaSentence := fmt.Sprintf("$%s*%s\r\n", gsaBody, calculateNmeaChecksum(gsaBody))

					// 4.5. Send packets
					sentences := []string{ggaSentence, rmcSentence, gsaSentence}
					for _, s := range sentences {
						if connUDP != nil {
							connUDP.Write([]byte(s))
						}
						if serialPort != nil {
							serialPort.Write([]byte(s))
						}
					}

					if *verbosePtr {
						for _, s := range sentences {
							fmt.Print(s)
						}
					}
				}
			}
		}

		time.Sleep(1 * time.Second)
	}
}