package main

import (
	"fmt"
	"log"

	webpush "github.com/SherClockHolmes/webpush-go"
)

func main() {
	privateKey, publicKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		log.Fatal("Failed to generate VAPID keys:", err)
	}

	fmt.Printf("CALENDAR_VAPID_PUBLIC_KEY=%s\n", publicKey)
	fmt.Printf("CALENDAR_VAPID_PRIVATE_KEY=%s\n", privateKey)
}
