ALTER TABLE stations ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE stations ADD COLUMN pincode TEXT NOT NULL DEFAULT '';
ALTER TABLE stations ADD CONSTRAINT uniq_station_name_city UNIQUE (name, city);

ALTER TABLE connectors
    ADD COLUMN vehicle_class TEXT NOT NULL DEFAULT 'car'
    CHECK (vehicle_class IN ('car', 'two_three_wheeler'));

