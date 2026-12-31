package i18n

import (
	"fmt"
	"strings"
)

// Les textes que le serveur écrit pour des humains : mails d'alerte, messages des connecteurs, alertes du système, mails
// d'abonnement. Chaque entrée porte ses cinq langues dans l'ordre fr, en, de, es, pt. Les arguments se placent comme dans
// fmt.Sprintf ; un texte « un|plusieurs » sert aux pluriels (voir N).
var messages = map[string][5]string{}

func m(key string, fr, en, de, es, pt string) { messages[key] = [5]string{fr, en, de, es, pt} }

func index(lang string) int {
	for i, l := range langs {
		if l == lang {
			return i
		}
	}
	return 0
}

// T donne le texte d'une clé dans la langue demandée (le français si la langue ou la clé est inconnue), mis en forme avec args.
func T(lang, key string, args ...any) string {
	row, ok := messages[key]
	if !ok {
		return key
	}
	s := row[index(Normalize(lang))]
	if s == "" {
		s = row[0]
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// N écrit un nombre avec son nom au singulier ou au pluriel : le texte de la clé est « %d échec|%d échecs ». Le français
// met le singulier pour 0 et 1, les autres langues seulement pour 1.
func N(lang, key string, n int) string {
	row, ok := messages[key]
	if !ok {
		return key
	}
	l := Normalize(lang)
	s := row[index(l)]
	if s == "" {
		s = row[0]
	}
	one, many, found := strings.Cut(s, "|")
	if !found {
		many = one
	}
	if n == 1 || (l == "fr" && n == 0) {
		return fmt.Sprintf(one, n)
	}
	return fmt.Sprintf(many, n)
}

// Keys : les clés connues (pour les tests de couverture).
func Keys() []string {
	out := make([]string, 0, len(messages))
	for k := range messages {
		out = append(out, k)
	}
	return out
}

// Missing : les clés dont une langue n'a pas de texte.
func Missing() []string {
	var out []string
	for k, row := range messages {
		for i, s := range row {
			if strings.TrimSpace(s) == "" {
				out = append(out, k+" ("+langs[i]+")")
			}
		}
	}
	return out
}

func init() {
	// ---- alertes de domaine
	m("mass.head", "Panne générale probable : %d domaines sur %d sont tombés en panne en même temps.", "Probable general outage: %d domains out of %d went down at the same time.", "Wahrscheinlich ein allgemeiner Ausfall: %d von %d Domänen sind gleichzeitig ausgefallen.", "Probable caída general: %d dominios de %d se han caído a la vez.", "Provável falha geral: %d domínios em %d caíram ao mesmo tempo.")
	m("mass.why", "Une coupure aussi large vient en général du réseau de la surveillance (connexion, DNS…) plutôt que des sites eux-mêmes.", "An outage this wide usually comes from the monitoring network (connection, DNS…) rather than from the sites themselves.", "Ein so großer Ausfall liegt meist am Netzwerk der Überwachung (Verbindung, DNS …) und nicht an den Websites selbst.", "Una caída tan amplia suele venir de la red de la supervisión (conexión, DNS…) más que de los propios sitios.", "Uma falha tão ampla vem em geral da rede da monitorização (ligação, DNS…) e não dos próprios sites.")
	m("mass.subject", "Panne générale probable : %d domaines en panne", "Probable general outage: %d domains down", "Wahrscheinlich allgemeiner Ausfall: %d Domänen ausgefallen", "Probable caída general: %d dominios caídos", "Provável falha geral: %d domínios em falha")
	m("detail", "Détail : %s", "Details: %s", "Details: %s", "Detalle: %s", "Detalhe: %s")
	m("cause", "Cause : %s", "Cause: %s", "Ursache: %s", "Causa: %s", "Causa: %s")
	m("measures", "Mesures : %s", "Measurements: %s", "Messwerte: %s", "Mediciones: %s", "Medições: %s")
	m("label.down", "Panne", "Outage", "Ausfall", "Caída", "Falha")
	m("label.slow", "Lenteur", "Slowness", "Verlangsamung", "Lentitud", "Lentidão")
	m("label.cert", "Certificat", "Certificate", "Zertifikat", "Certificado", "Certificado")
	m("label.name", "Nom de domaine", "Domain name", "Domainname", "Nombre de dominio", "Nome de domínio")
	m("label.restored", "Rétabli", "Restored", "Wiederhergestellt", "Restablecido", "Restabelecido")
	m("label.slowOk", "Temps de réponse normal", "Response time back to normal", "Antwortzeit wieder normal", "Tiempo de respuesta normal", "Tempo de resposta normal")
	m("head", "%s : %s", "%s: %s", "%s: %s", "%s: %s", "%s: %s")
	m("down.since", "En panne depuis %s (%s)", "Down since %s (%s)", "Ausgefallen seit %s (%s)", "Caída desde las %s (%s)", "Em falha desde as %s (%s)")
	m("slow.since", "Lent depuis %s (%s)", "Slow since %s (%s)", "Langsam seit %s (%s)", "Lento desde las %s (%s)", "Lento desde as %s (%s)")
	m("n.failures", "%d échec consécutif|%d échecs consécutifs", "%d consecutive failure|%d consecutive failures", "%d aufeinanderfolgender Fehlschlag|%d aufeinanderfolgende Fehlschläge", "%d fallo consecutivo|%d fallos consecutivos", "%d falha consecutiva|%d falhas consecutivas")
	m("n.measures", "%d mesure consécutive|%d mesures consécutives", "%d consecutive measurement|%d consecutive measurements", "%d aufeinanderfolgende Messung|%d aufeinanderfolgende Messungen", "%d medición consecutiva|%d mediciones consecutivas", "%d medição consecutiva|%d medições consecutivas")
	m("n.days", "%d jour|%d jours", "%d day|%d days", "%d Tag|%d Tage", "%d día|%d días", "%d dia|%d dias")
	// Après « in » l'allemand met le datif : « in 5 Tagen ».
	m("n.days.in", "%d jour|%d jours", "%d day|%d days", "%d Tag|%d Tagen", "%d día|%d días", "%d dia|%d dias")
	m("restored.line", "Service rétabli à %s, après %s de panne (depuis %s)", "Service restored at %s, after %s of downtime (since %s)", "Dienst wiederhergestellt um %s, nach %s Ausfall (seit %s)", "Servicio restablecido a las %s, tras %s de caída (desde las %s)", "Serviço restabelecido às %s, após %s de falha (desde as %s)")
	m("slowOk.line", "Revenu à la normale à %s, après %s de lenteur (depuis %s)", "Back to normal at %s, after %s of slowness (since %s)", "Wieder normal um %s, nach %s Verlangsamung (seit %s)", "Vuelto a la normalidad a las %s, tras %s de lentitud (desde las %s)", "Voltou ao normal às %s, após %s de lentidão (desde as %s)")
	// Une lenteur dont le suivi s’arrête parce que le périmètre de la mesure a changé : rien ne dit que l’URL est redevenue rapide.
	m("label.slowCut", "Suivi de la lenteur interrompu", "Slowness tracking interrupted", "Verfolgung der Verlangsamung unterbrochen", "Seguimiento de la lentitud interrumpido", "Acompanhamento da lentidão interrompido")
	m("slowCut.line", "Incident fermé à %s (ouvert depuis %s). Le périmètre de la mesure a changé et les nouvelles durées ne se comparent pas aux précédentes. Aucun retour à la normale n’a été constaté.",
		"Incident closed at %s (open since %s). The measurement scope has changed and the new durations cannot be compared with the previous ones. No return to normal was observed.",
		"Vorfall um %s geschlossen (offen seit %s). Der Messumfang wurde geändert, und die neuen Zeiten sind mit den vorherigen nicht vergleichbar. Eine Rückkehr zum Normalzustand wurde nicht festgestellt.",
		"Incidente cerrado a las %s (abierto desde las %s). El alcance de la medición ha cambiado y las nuevas duraciones no se pueden comparar con las anteriores. No se ha constatado ninguna vuelta a la normalidad.",
		"Incidente fechado às %s (aberto desde as %s). O âmbito da medição mudou e as novas durações não podem ser comparadas com as anteriores. Não foi constatado nenhum regresso ao normal.")
	m("cert.line", "Expire le %s, %s : %s", "Expires on %s, %s: %s", "Läuft ab am %s, %s: %s", "Caduca el %s, %s: %s", "Expira em %s, %s: %s")
	m("cert.in", "dans %s", "in %s", "in %s", "dentro de %s", "dentro de %s")
	m("cert.expired", "A expiré le %s : urgent", "Expired on %s: urgent", "Abgelaufen am %s: dringend", "Caducó el %s: urgente", "Expirou em %s: urgente")
	m("cert.hosts", "Présenté par %s", "Presented by %s", "Vorgelegt von %s", "Presentado por %s", "Apresentado por %s")
	m("cert.renew", "à renouveler", "to be renewed", "zu erneuern", "por renovar", "a renovar")
	m("cert.urgent", "urgent", "urgent", "dringend", "urgente", "urgente")
	m("cert.changed", "A changé d’autorité : %s. Le nouveau certificat expire le %s.", "Changed authority: %s. The new certificate expires on %s.",
		"Hat die Zertifizierungsstelle gewechselt: %s. Das neue Zertifikat läuft am %s ab.", "Ha cambiado de autoridad: %s. El nuevo certificado caduca el %s.",
		"Mudou de autoridade: %s. O novo certificado expira em %s.")
	// Où une requête s’est arrêtée, d’après le moteur de mesure : une phase, puis l’étape du parcours après une redirection.
	m("at.phase", "phase %s", "%s phase", "Phase %s", "fase %s", "fase %s")
	m("at.setup", "préparation de la requête", "request preparation", "Vorbereitung der Anfrage", "preparación de la solicitud", "preparação do pedido")
	m("at.send", "envoi de la requête", "sending of the request", "Senden der Anfrage", "envío de la solicitud", "envio do pedido")
	m("at.step", "étape %d", "step %d", "Schritt %d", "etapa %d", "etapa %d")
	m("domain.urls", "%s (%d URL)", "%s (%d URLs)", "%s (%d URLs)", "%s (%d URL)", "%s (%d URLs)")
	m("domains.list", "%d domaines (%s)", "%d domains (%s)", "%d Domänen (%s)", "%d dominios (%s)", "%d domínios (%s)")
	m("phase.connect", "Connexion", "Connection", "Verbindung", "Conexión", "Ligação") // textes enregistrés avant le nom « TCP »
	m("phase.connectProxy", "TCP et proxy", "TCP and proxy", "TCP und Proxy", "TCP y proxy", "TCP e proxy")
	m("phase.download", "Téléchargement", "Download", "Download", "Descarga", "Transferência")
	m("subscribed.all", "Vous recevez cet e-mail car vous êtes abonné aux alertes de tous les domaines.", "You are receiving this email because you are subscribed to the alerts of all domains.", "Sie erhalten diese E-Mail, weil Sie die Alarme aller Domänen abonniert haben.", "Recibe este correo porque está suscrito a las alertas de todos los dominios.", "Recebe este e-mail porque está subscrito aos alertas de todos os domínios.")
	m("subscribed.some", "Vous recevez cet e-mail car vous êtes abonné aux alertes de : %s.", "You are receiving this email because you are subscribed to the alerts of: %s.", "Sie erhalten diese E-Mail, weil Sie die Alarme von %s abonniert haben.", "Recibe este correo porque está suscrito a las alertas de: %s.", "Recebe este e-mail porque está subscrito aos alertas de: %s.")
	m("subscribed.groups", "Vous recevez cet e-mail car vous êtes abonné aux alertes des groupes : %s.", "You are receiving this email because you are subscribed to the alerts of the groups: %s.", "Sie erhalten diese E-Mail, weil Sie die Alarme der Gruppen %s abonniert haben.", "Recibe este correo porque está suscrito a las alertas de los grupos: %s.", "Recebe este e-mail porque está subscrito aos alertas dos grupos: %s.")
	m("account.footer", "Vous recevez cet e-mail car les alertes par e-mail sont activées sur votre compte.", "You are receiving this email because email alerts are turned on for your account.", "Sie erhalten diese E-Mail, weil die E-Mail-Alarme für Ihr Konto aktiviert sind.", "Recibe este correo porque las alertas por correo están activadas en su cuenta.", "Recebe este e-mail porque os alertas por e-mail estão ativados na sua conta.")
	m("manage", "Gérer ou arrêter ces alertes : %s", "Manage or stop these alerts: %s", "Diese Alarme verwalten oder beenden: %s", "Gestionar o detener estas alertas: %s", "Gerir ou parar estes alertas: %s")
	m("slow.usual", "Plus lent que d’habitude : %s au lieu de %s en général", "Slower than usual: %s instead of %s on average", "Langsamer als sonst: %s statt %s im Durchschnitt", "Más lento de lo habitual: %s en lugar de %s de media", "Mais lento do que o habitual: %s em vez de %s em média")
	m("slow.over", "Au-delà du seuil : %s", "Over the threshold: %s", "Über dem Schwellenwert: %s", "Por encima del umbral: %s", "Acima do limite: %s")
	m("slow.overTotal", "(le total est aussi plus lent que d’habitude : %s au lieu de %s)", "(the total is also slower than usual: %s instead of %s)", "(die Gesamtzeit ist ebenfalls langsamer als sonst: %s statt %s)", "(el total también es más lento de lo habitual: %s en lugar de %s)", "(o total também é mais lento do que o habitual: %s em vez de %s)")
	// ---- invitation d'un compte
	m("invite.subject", "Votre compte ntwrkperf", "Your ntwrkperf account", "Ihr ntwrkperf-Konto", "Su cuenta de ntwrkperf", "A sua conta ntwrkperf")
	m("invite.body", "Bonjour,\n\nUn compte ntwrkperf a été créé pour cette adresse.\nPour choisir votre mot de passe, ouvrez ce lien :\n\n%s\n\nLe lien est valable 7 jours et ne sert qu’une fois.\nSi vous n’attendiez pas cet e-mail, ignorez-le.\n", "Hello,\n\nAn ntwrkperf account has been created for this address.\nTo choose your password, open this link:\n\n%s\n\nThe link is valid for 7 days and can be used only once.\nIf you were not expecting this email, ignore it.\n", "Guten Tag,\n\nFür diese Adresse wurde ein ntwrkperf-Konto angelegt.\nUm Ihr Passwort zu wählen, öffnen Sie diesen Link:\n\n%s\n\nDer Link ist 7 Tage gültig und kann nur einmal verwendet werden.\nWenn Sie diese E-Mail nicht erwartet haben, ignorieren Sie sie.\n", "Hola,\n\nSe ha creado una cuenta de ntwrkperf para esta dirección.\nPara elegir su contraseña, abra este enlace:\n\n%s\n\nEl enlace es válido 7 días y solo sirve una vez.\nSi no esperaba este correo, ignórelo.\n", "Olá,\n\nFoi criada uma conta ntwrkperf para este endereço.\nPara escolher a sua palavra-passe, abra esta ligação:\n\n%s\n\nA ligação é válida durante 7 dias e só serve uma vez.\nSe não esperava este e-mail, ignore-o.\n")
	m("space.suspended.subject", "Votre espace ntwrkperf est suspendu", "Your ntwrkperf space is suspended", "Ihr ntwrkperf-Bereich ist gesperrt", "Su espacio de ntwrkperf está suspendido", "O seu espaço ntwrkperf está suspenso")
	m("space.suspended.body", "Bonjour,\n\nL’administration a suspendu l’espace de %s.\nSes URL ne sont plus mesurées et ses alertes ne partent plus. Les réglages sont conservés, ainsi que les mesures déjà faites, pendant la durée de conservation habituelle.\n\nPour en connaître la raison, contactez l’administrateur du site.\n", "Hello,\n\nThe administration has suspended the space of %s.\nIts URLs are no longer measured and its alerts are no longer sent. The settings are kept, and so are the past measurements, for the usual retention period.\n\nTo know why, contact the site administrator.\n", "Guten Tag,\n\ndie Verwaltung hat den Bereich von %s gesperrt.\nSeine URLs werden nicht mehr gemessen und seine Alarme nicht mehr versendet. Die Einstellungen bleiben erhalten, ebenso die bisherigen Messungen, für die übliche Aufbewahrungsdauer.\n\nDen Grund erfahren Sie bei der Administration der Website.\n", "Hola:\n\nLa administración ha suspendido el espacio de %s.\nSus URL ya no se miden y sus alertas ya no se envían. Los ajustes se conservan, así como las mediciones anteriores, durante el periodo de conservación habitual.\n\nPara conocer el motivo, contacte con la administración del sitio.\n", "Olá,\n\nA administração suspendeu o espaço de %s.\nOs seus URL já não são medidos e os seus alertas já não são enviados. As definições são conservadas, assim como as medições anteriores, durante o período de conservação habitual.\n\nPara saber o motivo, contacte a administração do site.\n")
	m("space.resumed.subject", "Votre espace ntwrkperf est réactivé", "Your ntwrkperf space is active again", "Ihr ntwrkperf-Bereich ist wieder aktiv", "Su espacio de ntwrkperf vuelve a estar activo", "O seu espaço ntwrkperf voltou a estar ativo")
	m("space.resumed.body", "Bonjour,\n\nL’administration a réactivé l’espace de %s.\nSes URL sont de nouveau mesurées, sauf celles qui étaient en pause.\n", "Hello,\n\nThe administration has reactivated the space of %s.\nIts URLs are measured again, except the ones that were paused.\n", "Guten Tag,\n\ndie Verwaltung hat den Bereich von %s wieder aktiviert.\nSeine URLs werden wieder gemessen, außer den pausierten.\n", "Hola:\n\nLa administración ha reactivado el espacio de %s.\nSus URL vuelven a medirse, salvo las que estaban en pausa.\n", "Olá,\n\nA administração reativou o espaço de %s.\nOs seus URL voltam a ser medidos, exceto os que estavam em pausa.\n")
	// ---- messages d'essai
	m("test.channel.title", "ntwrkperf : message de test", "ntwrkperf: test message", "ntwrkperf: Testnachricht", "ntwrkperf: mensaje de prueba", "ntwrkperf: mensagem de teste")
	m("test.channel.text", "Ce message vérifie que ce canal fonctionne. Les alertes de panne arriveront ici.", "This message checks that this channel works. Outage alerts will arrive here.", "Diese Nachricht prüft, ob dieser Kanal funktioniert. Ausfallalarme kommen hier an.", "Este mensaje comprueba que este canal funciona. Las alertas de caída llegarán aquí.", "Esta mensagem verifica que este canal funciona. Os alertas de falha chegarão aqui.")
	m("test.mail.subject", "E-mail de test de ntwrkperf", "Monitoring test email", "Test-E-Mail der Überwachung", "Correo de prueba de la supervisión", "E-mail de teste da monitorização")
	m("test.mail.body", "Cet e-mail confirme que l’envoi fonctionne.\n\nServeur : %s, port %d\nExpéditeur : %s\nEnvoyé le %s\n", "This email confirms that sending works.\n\nServer: %s, port %d\nSender: %s\nSent on %s\n", "Diese E-Mail bestätigt, dass der Versand funktioniert.\n\nServer: %s, Port %d\nAbsender: %s\nGesendet am %s\n", "Este correo confirma que el envío funciona.\n\nServidor: %s, puerto %d\nRemitente: %s\nEnviado el %s\n", "Este e-mail confirma que o envio funciona.\n\nServidor: %s, porta %d\nRemetente: %s\nEnviado em %s\n")
	// ---- alertes de groupe
	m("g.down.head", "Panne du groupe : %s", "Group outage: %s", "Gruppenausfall: %s", "Caída del grupo: %s", "Falha do grupo: %s")
	m("g.slow.head", "Lenteur du groupe : %s", "Group slowness: %s", "Gruppen-Verlangsamung: %s", "Lentitud del grupo: %s", "Lentidão do grupo: %s")
	m("g.down.since", "En panne depuis %s", "Down since %s", "Ausgefallen seit %s", "Caído desde las %s", "Em falha desde as %s")
	m("g.slow.since", "Lent depuis %s", "Slow since %s", "Langsam seit %s", "Lento desde las %s", "Lento desde as %s")
	m("g.restored.head", "Rétabli : groupe %s", "Restored: group %s", "Wiederhergestellt: Gruppe %s", "Restablecido: grupo %s", "Restabelecido: grupo %s")
	m("g.slowOk.head", "Temps de réponse normal : groupe %s", "Response time back to normal: group %s", "Antwortzeit wieder normal: Gruppe %s", "Tiempo de respuesta normal: grupo %s", "Tempo de resposta normal: grupo %s")
	m("g.slowCut.head", "Suivi de la lenteur interrompu : groupe %s", "Slowness tracking interrupted: group %s", "Verfolgung der Verlangsamung unterbrochen: Gruppe %s", "Seguimiento de la lentitud interrumpido: grupo %s", "Acompanhamento da lentidão interrompido: grupo %s")
	m("g.slowCut.line", "Incident fermé à %s (ouvert depuis %s). Le périmètre de la mesure a changé pour une URL lente du groupe et ses nouvelles durées ne se comparent pas aux précédentes. Aucun retour à la normale n’a été constaté pour cette URL.",
		"Incident closed at %s (open since %s). The measurement scope has changed for a slow URL of the group and its new durations cannot be compared with the previous ones. No return to normal was observed for this URL.",
		"Vorfall um %s geschlossen (offen seit %s). Der Messumfang einer langsamen URL der Gruppe wurde geändert, und ihre neuen Zeiten sind mit den vorherigen nicht vergleichbar. Für diese URL wurde keine Rückkehr zum Normalzustand festgestellt.",
		"Incidente cerrado a las %s (abierto desde las %s). El alcance de la medición ha cambiado para una URL lenta del grupo y sus nuevas duraciones no se pueden comparar con las anteriores. No se ha constatado ninguna vuelta a la normalidad de esta URL.",
		"Incidente fechado às %s (aberto desde as %s). O âmbito da medição mudou para um URL lento do grupo e as suas novas durações não podem ser comparadas com as anteriores. Não foi constatado nenhum regresso ao normal deste URL.")
	m("g.restored.line", "Service rétabli à %s, après %s de panne (depuis %s)", "Service restored at %s, after %s of downtime (since %s)", "Dienst wiederhergestellt um %s, nach %s Ausfall (seit %s)", "Servicio restablecido a las %s, tras %s de caída (desde las %s)", "Serviço restabelecido às %s, após %s de falha (desde as %s)")
	m("g.label1", "groupe %s", "group %s", "Gruppe %s", "grupo %s", "grupo %s")
	m("g.labelN", "groupes %s", "groups %s", "Gruppen %s", "grupos %s", "grupos %s")
	// ---- alertes du système
	m("sys.stopped.title", "Le service de collecte ne répond plus", "The collection service is no longer responding", "Der Erfassungsdienst antwortet nicht mehr", "El servicio de recogida ya no responde", "O serviço de recolha já não responde")
	m("sys.stopped.body", "Le service de collecte, qui effectue les mesures, n’a plus donné signe de vie depuis %s (il y a %d min).\nTant qu’il est arrêté, aucune mesure n’est faite : aucune alerte de panne ne peut être envoyée.\n\nVérifiez le service : docker compose logs checker\nPour le relancer : docker compose up -d checker\n", "The collection service, which takes the measurements, has not shown any sign of life since %s (%d min ago).\nWhile it is stopped, no measurement is made: no outage alert can go out.\n\nCheck the service: docker compose logs checker\nTo restart it: docker compose up -d checker\n", "Der Erfassungsdienst, der die Messungen durchführt, hat seit %s kein Lebenszeichen mehr gegeben (vor %d Min.).\nSolange er gestoppt ist, wird keine Messung durchgeführt: Kein Ausfallalarm kann rausgehen.\n\nPrüfen Sie den Dienst: docker compose logs checker\nZum Neustart: docker compose up -d checker\n", "El servicio de recogida, que hace las mediciones, no da señales de vida desde las %s (hace %d min).\nMientras esté detenido, no se hace ninguna medición: no puede salir ninguna alerta de caída.\n\nCompruebe el servicio: docker compose logs checker\nPara reiniciarlo: docker compose up -d checker\n", "O serviço de recolha, que faz as medições, não dá sinal de vida desde as %s (há %d min).\nEnquanto estiver parado, não é feita nenhuma medição: nenhum alerta de falha pode sair.\n\nVerifique o serviço: docker compose logs checker\nPara o reiniciar: docker compose up -d checker\n")
	m("sys.resumed.title", "Le service de collecte a repris", "The collection service is back", "Der Erfassungsdienst läuft wieder", "El servicio de recogida ha vuelto", "O serviço de recolha voltou")
	m("sys.resumed.body", "Le service de collecte est de nouveau en marche. Il ne répondait plus depuis %s (%d min) : aucune mesure n’a été enregistrée pendant ce temps, et les pannes éventuelles de cette période n’ont pas été vues.\n", "The collection service is running again. It had not responded since %s (%d min): no measurement was recorded during that time, and any outages in that period were not seen.\n", "Der Erfassungsdienst läuft wieder. Er hatte seit %s (%d Min.) nicht geantwortet: In dieser Zeit wurde keine Messung aufgezeichnet, und mögliche Ausfälle in diesem Zeitraum wurden nicht gesehen.\n", "El servicio de recogida vuelve a funcionar. No respondía desde las %s (%d min): no se registró ninguna medición durante ese tiempo, y las posibles caídas de ese periodo no se vieron.\n", "O serviço de recolha voltou a funcionar. Não respondia desde as %s (%d min): nenhuma medição foi registada durante esse tempo, e as eventuais falhas desse período não foram vistas.\n")
	m("sys.net.title", "Le réseau du service de collecte est interrompu", "The collection service’s network is interrupted", "Das Netzwerk des Erfassungsdienstes ist unterbrochen", "La red del servicio de recogida está interrumpida", "A rede do serviço de recolha está interrompida")
	m("sys.net.body", "Depuis %s, le service de collecte n’atteint plus Internet. Ce n’est pas un problème de vos sites : les contrôles en échec sont écartés, sans incident ni alerte, jusqu’au retour du réseau.\n\nVérifiez la connexion de la machine qui héberge le service de collecte (réseau, pare-feu, DNS).\n", "Since %s, the collection service no longer reaches the Internet. This is not a problem with your sites: failed measurements are ignored, with no incident or alert, until the network returns.\n\nCheck the connection of the machine hosting the collection service (network, firewall, DNS).\n", "Seit %s erreicht der Erfassungsdienst das Internet nicht mehr. Das ist kein Problem Ihrer Websites: Fehlgeschlagene Messungen werden ignoriert, ohne Vorfall und ohne Alarm, bis das Netzwerk zurückkehrt.\n\nPrüfen Sie die Verbindung der Maschine, die den Erfassungsdienst hostet (Netzwerk, Firewall, DNS).\n", "Desde las %s, el servicio de recogida ya no alcanza Internet. No es un problema de sus sitios: las mediciones fallidas se ignoran, sin incidente ni alerta, hasta que vuelva la red.\n\nCompruebe la conexión de la máquina que aloja el servicio de recogida (red, cortafuegos, DNS).\n", "Desde as %s, o serviço de recolha já não chega à Internet. Não é um problema dos seus sites: as medições falhadas são ignoradas, sem incidente nem alerta, até a rede regressar.\n\nVerifique a ligação da máquina que aloja o serviço de recolha (rede, firewall, DNS).\n")
	m("sys.netBack.title", "Le réseau du service de collecte est rétabli", "The collection service’s network is restored", "Das Netzwerk des Erfassungsdienstes ist wiederhergestellt", "La red del servicio de recogida se ha restablecido", "A rede do serviço de recolha foi restabelecida")
	m("sys.netBack.body", "Le service de collecte atteint de nouveau Internet. Son réseau était interrompu depuis %s (%d min) : les contrôles en échec pendant ce temps ont été écartés, donc les graphiques ont un trou, et une vraie panne survenue pendant ce temps n’a pas été vue.\n", "The collection service reaches the Internet again. Its network had been interrupted since %s (%d min): failed measurements during that time were ignored, so the charts have a gap, and a real outage that happened during that time was not seen.\n", "Der Erfassungsdienst erreicht das Internet wieder. Sein Netzwerk war seit %s (%d Min.) unterbrochen: Fehlgeschlagene Messungen in dieser Zeit wurden ignoriert, die Diagramme haben also eine Lücke, und ein echter Ausfall in dieser Zeit wurde nicht gesehen.\n", "El servicio de recogida vuelve a alcanzar Internet. Su red estaba interrumpida desde las %s (%d min): las mediciones fallidas durante ese tiempo se ignoraron, así que los gráficos tienen un hueco, y una caída real ocurrida en ese tiempo no se vio.\n", "O serviço de recolha volta a chegar à Internet. A sua rede estava interrompida desde as %s (%d min): as medições falhadas durante esse tempo foram ignoradas, pelo que os gráficos têm um buraco, e uma falha real ocorrida nesse tempo não foi vista.\n")
	m("sys.platform.title", "La plateforme de surveillance est dégradée", "The monitoring platform is degraded", "Die Überwachungsplattform ist beeinträchtigt", "La plataforma de supervisión está degradada", "A plataforma de supervisão está degradada")
	m("sys.platform.body", "Depuis %s, ntwrkperf ne fonctionne plus normalement. Symptômes (composant:raison) :\n- %s\n\nCe n’est pas forcément un problème de vos sites. Le détail et une recommandation de vérification par symptôme sont dans l’administration, Paramètres > Système > Santé de la plateforme. Un seul message est envoyé pour cet épisode, et un autre à son retour à la normale.\n", "Since %s, ntwrkperf is no longer working normally. Symptoms (component:reason):\n- %s\n\nThis is not necessarily a problem with your sites. The details and a lead to check for each symptom are in the administration, Settings > System > Platform health. Only one message is sent for this episode, and another when it returns to normal.\n", "Seit %s funktioniert ntwrkperf nicht mehr normal. Symptome (Komponente:Grund):\n- %s\n\nDas ist nicht unbedingt ein Problem Ihrer Websites. Details und ein Prüfhinweis je Symptom stehen in der Verwaltung, Einstellungen > System > Zustand der Plattform. Für diese Episode wird nur eine Nachricht gesendet, und eine weitere bei der Rückkehr zur Normalität.\n", "Desde las %s, ntwrkperf ya no funciona con normalidad. Síntomas (componente:motivo):\n- %s\n\nNo es necesariamente un problema de sus sitios. El detalle y una pista de verificación por síntoma están en la administración, Ajustes > Sistema > Salud de la plataforma. Solo se envía un mensaje para este episodio, y otro cuando vuelva a la normalidad.\n", "Desde as %s, o ntwrkperf já não funciona normalmente. Sintomas (componente:motivo):\n- %s\n\nNão é necessariamente um problema dos seus sites. O detalhe e uma pista de verificação por sintoma estão na administração, Definições > Sistema > Saúde da plataforma. Só é enviada uma mensagem para este episódio, e outra quando voltar ao normal.\n")
	m("sys.platformBack.title", "La plateforme de surveillance fonctionne de nouveau normalement", "The monitoring platform is working normally again", "Die Überwachungsplattform funktioniert wieder normal", "La plataforma de supervisión vuelve a funcionar con normalidad", "A plataforma de supervisão voltou a funcionar normalmente")
	m("sys.platformBack.body", "ntwrkperf fonctionne de nouveau normalement. L’épisode avait commencé à %s (%d min). La chronologie de l’administration (Santé de la plateforme) en garde la trace.\n", "ntwrkperf is working normally again. The episode had started at %s (%d min). The timeline in the administration (Platform health) keeps a record of it.\n", "ntwrkperf funktioniert wieder normal. Die Episode hatte um %s begonnen (%d Min.). Die Chronik der Verwaltung (Zustand der Plattform) bewahrt sie auf.\n", "ntwrkperf vuelve a funcionar con normalidad. El episodio había empezado a las %s (%d min). La cronología de la administración (Salud de la plataforma) guarda su rastro.\n", "O ntwrkperf voltou a funcionar normalmente. O episódio tinha começado às %s (%d min). A cronologia da administração (Saúde da plataforma) guarda o seu registo.\n")
	// ---- abonnements
	m("subs.confirm.subject", "Confirmez vos alertes pour %s", "Confirm your alerts for %s", "Bestätigen Sie Ihre Alarme für %s", "Confirme sus alertas para %s", "Confirme os seus alertas para %s")
	m("subs.confirm.body", "Bonjour,\n\nQuelqu’un a demandé que cette adresse reçoive un e-mail à chaque panne %s.\n\nPour la confirmer, ouvrez ce lien puis cliquez sur « Confirmer » :\n%s\n\nSans confirmation, vous ne recevrez rien. Si vous n’êtes pas à l’origine de cette demande, ignorez cet e-mail.\n", "Hello,\n\nSomeone asked for this address to receive an email for every outage %s.\n\nTo confirm it, open this link then click “Confirm”:\n%s\n\nWithout confirmation, you will receive nothing. If you did not make this request, ignore this email.\n", "Guten Tag,\n\njemand hat darum gebeten, dass diese Adresse bei jedem Ausfall %s eine E-Mail erhält.\n\nUm sie zu bestätigen, öffnen Sie diesen Link und klicken Sie auf „Bestätigen“:\n%s\n\nOhne Bestätigung erhalten Sie nichts. Wenn Sie diese Anfrage nicht gestellt haben, ignorieren Sie diese E-Mail.\n", "Hola,\n\nAlguien ha pedido que esta dirección reciba un correo en cada caída %s.\n\nPara confirmarla, abra este enlace y haga clic en «Confirmar»:\n%s\n\nSin confirmación, no recibirá nada. Si usted no ha hecho esta solicitud, ignore este correo.\n", "Olá,\n\nAlguém pediu que este endereço receba um e-mail a cada falha %s.\n\nPara o confirmar, abra esta ligação e clique em «Confirmar»:\n%s\n\nSem confirmação, não receberá nada. Se não fez este pedido, ignore este e-mail.\n")
	m("subs.of.domain", "de %s", "of %s", "von %s", "de %s", "de %s")
	m("subs.of.all", "de tous les domaines", "of all domains", "aller Domänen", "de todos los dominios", "de todos os domínios")
	m("subs.of.group", "du groupe « %s »", "of the group “%s”", "der Gruppe „%s“", "del grupo «%s»", "do grupo «%s»")
	m("subs.what.domain", "%s", "%s", "%s", "%s", "%s")
	m("subs.what.all", "tous les domaines", "all domains", "alle Domänen", "todos los dominios", "todos os domínios")
	m("subs.what.group", "le groupe « %s »", "the group “%s”", "die Gruppe „%s“", "el grupo «%s»", "o grupo «%s»")
	m("subs.on.subject", "Alertes activées pour %s", "Alerts enabled for %s", "Alarme aktiviert für %s", "Alertas activadas para %s", "Alertas ativados para %s")
	m("subs.on.body", "Bonjour,\n\nVous recevrez désormais un e-mail quand %s, puis quand c’est rétabli.\n\nGérer ou arrêter ces alertes :\n%s\n", "Hello,\n\nYou will now receive an email when %s, then when it is restored.\n\nManage or stop these alerts:\n%s\n", "Guten Tag,\n\nSie erhalten künftig eine E-Mail, wenn %s, und eine weitere, wenn es wiederhergestellt ist.\n\nDiese Alarme verwalten oder beenden:\n%s\n", "Hola,\n\nA partir de ahora recibirá un correo cuando %s y otro cuando se restablezca.\n\nGestionar o detener estas alertas:\n%s\n", "Olá,\n\nA partir de agora receberá um e-mail quando %s e outro quando for restabelecido.\n\nGerir ou parar estes alertas:\n%s\n")
	m("subs.when.group", "%s est en panne ou lent", "%s is down or slow", "%s ausgefallen oder langsam ist", "%s está caído o lento", "%s está em falha ou lento")
	m("subs.when.all", "une URL de tous les domaines tombe en panne", "a URL of any domain goes down", "eine URL einer beliebigen Domäne ausfällt", "una URL de cualquier dominio se cae", "um URL de qualquer domínio cai")
	m("subs.when.domain", "une URL de %s tombe en panne", "a URL of %s goes down", "eine URL von %s ausfällt", "una URL de %s se cae", "um URL de %s cai")
}
