// Command motionexamples writes the motion-study examples (M17) to
// captures/data: the spring-loaded deck box and the car driven by the
// motor test sketch.
//
//	go run ./tools/motionexamples
package main

import (
	"log"
	"os"

	"forma/doc"
)

func main() {
	hex, err := os.ReadFile("avr/testdata/motor.hex")
	if err != nil {
		log.Fatal(err)
	}
	for name, d := range map[string]*doc.Document{
		"captures/data/deck_box.forma":   doc.MotionDeckBox(),
		"captures/data/motion_car.forma": doc.MotionCar(string(hex)),
	} {
		for _, f := range d.Features {
			if f.Err != "" {
				log.Fatalf("%s: %s: %s", name, f.Name, f.Err)
			}
		}
		if err := os.WriteFile(name, d.Marshal(), 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", name)
	}
}
