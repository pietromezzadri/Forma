// A robot car on two TT gear motors, each behind a TB6612 H-bridge: the
// left one on D7 / D8 (direction) with its enable (speed, PWM) on D6, the
// right one on D4 / D2 with its enable on D5 (on the 4WD kit each pin drives
// both motors of its side). It drives a square: forward,
// then the wheels turn opposite ways for a quarter turn, again and again.
const int L1 = 7, L2 = 8, LE = 6;
const int R1 = 4, R2 = 2, RE = 5;

// side runs one motor: speed from -255 (full back) to 255 (full forward).
void side(int in1, int in2, int en, int speed) {
  digitalWrite(in1, speed > 0 ? HIGH : LOW);
  digitalWrite(in2, speed < 0 ? HIGH : LOW);
  analogWrite(en, abs(speed));
}

void drive(int left, int right, unsigned long ms) {
  side(L1, L2, LE, left);
  side(R1, R2, RE, right);
  delay(ms);
}

void setup() {
  int pins[] = {L1, L2, LE, R1, R2, RE};
  for (int p : pins) pinMode(p, OUTPUT);
}

void loop() {
  drive(200, 200, 1500);  // forward
  drive(0, 0, 300);       // stop
  drive(-160, 160, 710);  // turn left on the spot
  drive(0, 0, 300);
}
