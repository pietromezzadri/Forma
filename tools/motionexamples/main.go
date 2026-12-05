// Command motionexamples writes the motion-study examples (M17) to
// captures/data: the deck boxes (spring-loaded, gear-lift, hinged) and the cars.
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
		"captures/data/deck_box.forma":      doc.MotionDeckBox(),
		"captures/data/gear_lift_box.forma": doc.MotionGearLiftBox(),
		"captures/data/hinged_box.forma":    doc.MotionHingedMagnetBox(),
		"captures/data/motion_car.forma":    doc.MotionCar(string(hex)),
		"captures/data/key_car.forma":       doc.MotionKeyCar(false),
		"captures/data/steer_car.forma":     doc.MotionKeyCar(true),
		"captures/data/robot_car.forma":     doc.MotionRobotCar(),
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
