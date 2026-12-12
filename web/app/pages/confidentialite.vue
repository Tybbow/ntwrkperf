<script setup lang="ts">
// Politique de confidentialité : ce que le site collecte, pourquoi, combien de temps, et comment exercer ses droits.
useSeoPage({
  title: 'Politique de confidentialité · ntwrkperf',
  description: 'Les données personnelles que ntwrkperf traite (adresse mail des alertes, journaux techniques, préférences d\'affichage), leur durée de conservation et vos droits.',
  path: '/confidentialite',
})
</script>

<template>
  <LegalDoc title="Confidentialité" intro="Ce que ce site sait de vous, pourquoi, pendant combien de temps, et comment le faire corriger ou effacer.">
    <section>
      <h2 class="section-title">1. Responsable du traitement</h2>
      <p>
        Le responsable du traitement est {{ LEGAL.publisher }}, éditeur du site (voir les
        <NuxtLinkLocale to="/mentions-legales">mentions légales</NuxtLinkLocale>). Contact :
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">2. Ce qui est traité, et pourquoi</h2>
      <ul>
        <li>
          <strong>Votre adresse mail, si vous vous abonnez aux alertes.</strong> Elle sert uniquement à vous envoyer un mail
          quand un domaine suivi tombe en panne, puis quand il est rétabli. Base légale : votre consentement. Rien n'est
          envoyé tant que vous n'avez pas confirmé l'abonnement par le lien reçu par mail.
        </li>
        <li>
          <strong>Des journaux techniques du serveur</strong> (adresse IP, date, page demandée), tenus par l'hébergement pour
          la sécurité et le bon fonctionnement du site. Base légale : l'intérêt légitime de l'éditeur à protéger son service.
          Ils sont conservés pour une durée limitée.
        </li>
        <li>
          <strong>Des préférences d'affichage dans votre navigateur</strong> (voir le point 4), sans lien avec votre identité.
        </li>
      </ul>
      <p>
        Les mesures de disponibilité et de temps de réponse portent sur des sites web, pas sur des personnes : elles ne
        contiennent aucune donnée personnelle de visiteur.
      </p>
    </section>

    <section>
      <h2 class="section-title">3. Durée de conservation</h2>
      <p>
        Une adresse mail est conservée tant que l'abonnement existe. Chaque mail d'alerte contient un lien pour se
        désabonner. Le désabonnement supprime l'adresse. Vous pouvez aussi demander sa suppression par mail.
      </p>
    </section>

    <section>
      <h2 class="section-title">4. Cookies et stockage dans le navigateur</h2>
      <p>
        Le site n'utilise ni traceur, ni mesure d'audience, ni publicité, ni service tiers : les polices et les scripts sont
        servis par le site lui-même. Il enregistre seulement, dans votre navigateur :
      </p>
      <ul>
        <li>deux cookies de préférence, <code>monitoring-vue</code> (liste, grille, ruche ou favicons) et <code>monitoring-par</code> (nombre de lignes par page), conservés un an.</li>
        <li>dans le stockage local, la liste des notifications que vous avez déjà lues.</li>
      </ul>
      <p>
        Ces données ne quittent pas votre navigateur pour être analysées et ne servent à aucun suivi : elles sont
        strictement nécessaires au confort d'affichage que vous avez choisi, et ne demandent donc pas de bandeau de consentement.
        Vous pouvez les effacer à tout moment depuis les réglages de votre navigateur.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Destinataires</h2>
      <p>
        Vos données ne sont ni vendues, ni cédées. Elles sont traitées par l'éditeur et hébergées chez
        {{ LEGAL.host.name }}. Les mails d'alerte sont envoyés depuis ce même hébergement.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Vos droits</h2>
      <p>
        Vous pouvez demander l'accès à vos données, leur rectification, leur effacement, la limitation de leur traitement,
        vous y opposer, et retirer votre consentement à tout moment. Écrivez à
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a> : une réponse vous est donnée dans un délai d'un mois.
        Si vous estimez que vos droits ne sont pas respectés, vous pouvez saisir la
        <a href="https://www.cnil.fr/" target="_blank" rel="noopener">CNIL</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Modifications</h2>
      <p>
        Cette page peut évoluer, par exemple si une fonction du site traite de nouvelles données. La date de dernière mise
        à jour est indiquée en haut de page.
      </p>
    </section>
  </LegalDoc>
</template>
