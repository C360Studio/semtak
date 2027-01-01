# cot-codec Specification

## Purpose
How SemTak reads, writes and splits Cursor on Target events: what it refuses, what it keeps unchanged, and the size limits it holds, so that a forwarded event never costs a receiver its connection.
## Requirements
### Requirement: Event parsing

The codec SHALL read one Cursor on Target XML event into its attributes, its point and its detail. It SHALL refuse, with an error naming the fault, an event that has a blank or missing `uid`, `type` or `how`, has a `time`, `start` or `stale` that is not a zoned timestamp, does not have exactly one point with five finite numbers and a latitude and longitude in range, or has more than one detail. A missing detail SHALL be accepted.

#### Scenario: Position report

- **GIVEN** a well-formed position report
- **WHEN** it is parsed
- **THEN** every attribute, the point and the detail are available

#### Scenario: Missing required part

- **GIVEN** an event without one of the required attributes or point values
- **WHEN** it is parsed
- **THEN** it is refused with an error naming that part

### Requirement: Malformed XML

The codec SHALL refuse, with an error naming the fault, an event that has a syntax error Go's standard XML decoder reports, unbalanced elements or an undeclared entity, that repeats an attribute name on any element including those inside detail, that has an XML declaration inside it, or that is followed by anything but whitespace.

#### Scenario: Repeated attribute inside detail

- **GIVEN** an event whose detail has a `contact` with two `callsign` attributes
- **WHEN** it is parsed
- **THEN** it is refused with an error naming `callsign`

### Requirement: Content that disconnects a receiver

The codec SHALL refuse an event that contains an XML directive, nests elements more than 32 deep, or holds the text `</event>` inside its detail.

#### Scenario: Document declaration inside detail

- **GIVEN** an event whose detail contains a `<!DOCTYPE` directive
- **WHEN** it is parsed
- **THEN** it is refused

### Requirement: Event writing

The codec SHALL write an event as an XML declaration, a newline and the event, with nothing after `</event>`. The detail SHALL be written byte for byte as it was parsed, and attributes the codec does not know SHALL be kept. An output over 65,536 bytes, declaration included, SHALL be refused as too large, even when the event was accepted on parsing. Any other parsed event SHALL be written, and parsing what was written SHALL give an equal event, with times held to the millisecond.

#### Scenario: Unknown detail children

- **GIVEN** an event whose detail has children the codec does not know, with mixed quoting, whitespace and character references
- **WHEN** it is parsed and written
- **THEN** the detail's bytes are unchanged

#### Scenario: Output over the limit

- **GIVEN** an event that would be written as 65,537 bytes
- **WHEN** it is written
- **THEN** it is refused as too large, and one of 65,536 bytes is written and parses to an equal event

#### Scenario: Event that grows when rewritten

- **GIVEN** an event of at most 65,536 bytes as received whose written form is longer than that
- **WHEN** it is parsed and written
- **THEN** parsing succeeds and writing refuses it as too large

### Requirement: Detail access

The codec SHALL give read access to the `contact`, `__group` and `takv` elements and to the `marti` addressees of an event's detail, reading only direct children of detail.

#### Scenario: Directed event

- **GIVEN** an event whose `marti` names one callsign and one uid
- **WHEN** its addressees are read
- **THEN** both are returned in order

#### Scenario: Same name deeper in the detail

- **GIVEN** an event with a `contact` element only inside another child of detail
- **WHEN** its contact is read
- **THEN** none is reported

### Requirement: Stream splitting

The reader SHALL return each event in a byte stream from `<event` through the first following `</event>`, however the bytes are divided into reads. It SHALL discard whatever precedes `<event`, and SHALL NOT include discarded bytes in a result or an error.

#### Scenario: Events divided at any byte

- **GIVEN** two events, with and without an XML declaration and with whitespace around them
- **WHEN** they arrive one byte at a time
- **THEN** the reader returns the same two events as when they arrive in one read

#### Scenario: Authentication document first

- **GIVEN** a stream that starts with an `auth` document holding a password
- **WHEN** the first event is read
- **THEN** only the event is returned

#### Scenario: Stream ends inside an event

- **GIVEN** a stream that closes before `</event>`
- **WHEN** the next event is read
- **THEN** the reader reports an unexpected end, and a stream that closes between events reports a normal end

### Requirement: Oversized events

The reader SHALL take a size limit, SHALL report an event over it as too large without holding more than the limit plus one fixed-size read, and SHALL then continue with the next event.

#### Scenario: Oversized event before a good one

- **GIVEN** an event one byte over the limit followed by one exactly at it
- **WHEN** both are read
- **THEN** the first is reported as too large and the second is returned

