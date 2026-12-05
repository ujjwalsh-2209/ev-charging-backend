ALTER TABLE connectors DROP COLUMN vehicle_class;
ALTER TABLE stations DROP CONSTRAINT uniq_station_name_city;
ALTER TABLE stations DROP COLUMN pincode;
ALTER TABLE stations DROP COLUMN is_active;

