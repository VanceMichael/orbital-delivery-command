package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/VanceMichael/orbital-delivery-command/internal/delivery"
	"github.com/VanceMichael/orbital-delivery-command/internal/resource"
)

type Customer struct {
	ID string
	LegalName string
	CountryCode string
	ExternalRef string
	Active bool
	CreatedAt time.Time
}

func (s *Store) SeedCatalog(ctx context.Context, now time.Time) error {
	return s.Transact(ctx, func(tx *sql.Tx) error {
		customers := []Customer{
			{ID:"cus_demo_id", LegalName:"Southeast Asia Orbital Services", CountryCode:"SG", ExternalRef:"demo-sea-operator", Active:true, CreatedAt:now},
			{ID:"cus_demo_th", LegalName:"Regional Earth Observation Partner", CountryCode:"TH", ExternalRef:"demo-earth-observation", Active:true, CreatedAt:now},
		}
		for _, value := range customers {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO customers(id,legal_name,country_code,external_ref,active,created_at) VALUES(?,?,?,?,?,?)`, value.ID,value.LegalName,value.CountryCode,value.ExternalRef,value.Active,formatTime(value.CreatedAt)); err != nil { return mapError("store.seed_customer","customer",value.ID,err) }
		}
		windows := []resource.IntegrationWindow{
			{ID:"win_beijing_a",Site:"Beijing Integration Center",Bay:"A",StartsAt:now.Add(72*time.Hour),EndsAt:now.Add(96*time.Hour),Capacity:2,Status:resource.WindowOpen,Version:1},
			{ID:"win_hainan_b",Site:"Hainan Launch Site",Bay:"B",StartsAt:now.Add(120*time.Hour),EndsAt:now.Add(144*time.Hour),Capacity:1,Status:resource.WindowOpen,Version:1},
		}
		for _, value := range windows {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO integration_windows(id,site,bay,starts_at,ends_at,capacity,reserved,status,version) VALUES(?,?,?,?,?,?,?,?,?)`,value.ID,value.Site,value.Bay,formatTime(value.StartsAt),formatTime(value.EndsAt),value.Capacity,value.Reserved,value.Status,value.Version);err!=nil{return mapError("store.seed_window","window",value.ID,err)}
		}
		launches := []resource.LaunchResource{
			{ID:"launch_lm8_demo",Provider:"Commercial Launch Provider",Vehicle:"LM-8",LaunchAt:now.Add(168*time.Hour),MaxMassGrams:500000,MaxPowerMilliwatts:800000,Capacity:2,Version:1},
			{ID:"launch_kz_demo",Provider:"Responsive Launch Provider",Vehicle:"KZ-1A",LaunchAt:now.Add(240*time.Hour),MaxMassGrams:300000,MaxPowerMilliwatts:500000,Capacity:1,Version:1},
		}
		for _, value := range launches {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO launch_resources(id,provider,vehicle,launch_at,max_mass_grams,max_power_milliwatts,capacity,reserved,version) VALUES(?,?,?,?,?,?,?,?,?)`,value.ID,value.Provider,value.Vehicle,formatTime(value.LaunchAt),value.MaxMassGrams,value.MaxPowerMilliwatts,value.Capacity,value.Reserved,value.Version);err!=nil{return mapError("store.seed_launch","launch_resource",value.ID,err)}
		}
		return nil
	})
}

func (s *Store) InsertMilestonePlan(ctx context.Context,q Querier,missionID string,now time.Time) error {
	plan:=[]struct{code string;offset time.Duration}{
		{"contract_handover",24*time.Hour},
		{"export_clearance",72*time.Hour},
		{"payload_freeze",96*time.Hour},
		{"integration_complete",144*time.Hour},
		{"launch_handover",168*time.Hour},
		{"telemetry_acceptance",192*time.Hour},
	}
	for index,item:=range plan{
		value:=delivery.Milestone{ID:NewID("mil"),MissionID:missionID,Code:item.code,Position:index+1,Status:delivery.Pending,DueAt:now.Add(item.offset),Version:1}
		if _,err:=q.ExecContext(ctx,`INSERT INTO delivery_milestones(id,mission_id,code,position,status,due_at,completed_at,version) VALUES(?,?,?,?,?,?,?,?)`,value.ID,value.MissionID,value.Code,value.Position,value.Status,formatTime(value.DueAt),nil,value.Version);err!=nil{return mapError("store.insert_milestone","milestone",value.ID,err)}
	}
	return nil
}
