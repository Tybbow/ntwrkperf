package db

import (
	"context"

	"monitoring/internal/model"
)

// Envois aux abonnés pendant un passage incomplet (voir la table subscriber_deliveries) : quand un mail d'alerte part pour
// certains abonnés et échoue pour d'autres, ceux qui l'ont reçu sont notés ; la reprise n'envoie qu'aux autres. Les lignes d'un
// événement sont effacées quand il est noté comme annoncé (MarkNotified, MarkCertNotified, MarkGroupNotified).

// Genres d'événement d'un envoi.
const (
	DeliveryOpen         = "open"     // ouverture d'un incident d'URL
	DeliveryResolve      = "resolve"  // fermeture d'un incident d'URL
	DeliveryCert         = "cert"     // alerte de certificat ou de nom de domaine
	DeliveryGroupOpen    = "gopen"    // ouverture d'un incident de groupe
	DeliveryGroupResolve = "gresolve" // fermeture d'un incident de groupe
)

// Delivery : un événement reçu par un abonné.
type Delivery struct {
	Subscriber model.ID
	Kind       string
	Ref        model.ID
}

// SubscriberDeliveries : les événements en attente déjà reçus, abonné par abonné.
func (s *Store) SubscriberDeliveries(ctx context.Context) (map[Delivery]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT subscriber_id, kind, ref_id FROM subscriber_deliveries`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[Delivery]bool{}
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.Subscriber, &d.Kind, &d.Ref); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

// RecordSubscriberDeliveries note ces envois.
func (s *Store) RecordSubscriberDeliveries(ctx context.Context, ds []Delivery) error {
	if len(ds) == 0 {
		return nil
	}
	subs, kinds, refs := make([]int64, len(ds)), make([]string, len(ds)), make([]int64, len(ds))
	for i, d := range ds {
		subs[i], kinds[i], refs[i] = int64(d.Subscriber), d.Kind, int64(d.Ref)
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO subscriber_deliveries (subscriber_id, kind, ref_id)
		SELECT * FROM unnest($1::bigint[], $2::text[], $3::bigint[]) ON CONFLICT DO NOTHING`, subs, kinds, refs)
	return err
}

// forgetDeliveries efface les envois notés de ces événements : ils sont annoncés, plus rien n'est à reprendre.
func (s *Store) forgetDeliveries(ctx context.Context, kinds []string, ids []model.ID) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM subscriber_deliveries WHERE kind = ANY($1) AND ref_id = ANY($2)`, kinds, ids)
	return err
}
