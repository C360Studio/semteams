## ADDED Requirements

### Requirement: Boot runs on the effective configuration

After the configuration manager starts, every product boot step SHALL read the effective configuration it holds:
stream creation, the service defaults, tool and pause wiring, and the services and platform given to the service
manager. Only initial load and validation, NATS connection, logger construction, and configuration-manager
construction and arbitration SHALL read the file. Defaults SHALL be applied in memory, never to the bucket.

#### Scenario: A stored configuration wins over the file

- **GIVEN** a configuration bucket whose stored services and components differ from the file at the same version
- **WHEN** the product boots over that bucket
- **THEN** the service manager receives the stored service map plus the service-manager and metrics defaults
- **AND** streams declared by stored components exist after boot
- **AND** tool and pause wiring use the stored component settings and the effective platform
- **AND** boot writes no default service to the bucket

#### Scenario: First boot

- **GIVEN** an empty configuration bucket
- **WHEN** the product boots
- **THEN** it creates the same streams and services as the file declares, with the minted platform ID
