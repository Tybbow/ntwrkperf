<script setup lang="ts">
// Mentions légales : éditeur, directeur de la publication, hébergeur (obligatoires pour un site public en France).
const { locale } = useI18n()
const french = computed(() => locale.value === 'fr')
useSeoPage({
  title: () => (french.value ? 'Mentions légales · ntwrkperf' : 'Legal notice · ntwrkperf'),
  description: () => (french.value ? 'Éditeur, directeur de la publication et hébergeur du site ntwrkperf.' : 'Publisher, publication director and host of the ntwrkperf site.'),
  path: '/mentions-legales',
})
</script>

<template>
  <LegalDoc v-if="french" title="Mentions légales" intro="Les informations que la loi demande à un site internet : qui l'édite, qui le dirige et qui l'héberge.">
    <section>
      <h2 class="section-title">1. Éditeur du site</h2>
      <p>Le site est édité par :</p>
      <dl>
        <dt>Nom / raison sociale</dt><dd>{{ LEGAL.publisher }}</dd>
        <dt>Adresse e-mail</dt><dd><a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a></dd>
      </dl>
    </section>

    <section>
      <h2 class="section-title">2. Directeur de la publication</h2>
      <p>Le directeur de la publication est {{ LEGAL.publisher }}.</p>
    </section>

    <section>
      <h2 class="section-title">3. Hébergeur</h2>
      <p>Le site est hébergé par :</p>
      <dl>
        <dt>Nom de l’hébergeur</dt><dd>{{ LEGAL.host.name }}</dd>
        <dt>Adresse</dt><dd>{{ LEGAL.host.address }}</dd>
        <dt>Téléphone</dt><dd><a :href="`tel:${LEGAL.host.phoneHref}`">{{ LEGAL.host.phone }}</a></dd>
        <dt>Site web</dt><dd><a :href="LEGAL.host.url" target="_blank" rel="noopener">{{ LEGAL.host.url }}</a></dd>
      </dl>
      <p>Vous pouvez contacter {{ LEGAL.host.name }} pour toute information relative à l’hébergement du site.</p>
    </section>

    <section>
      <h2 class="section-title">4. Propriété intellectuelle</h2>
      <p>
        Le logiciel ntwrkperf est un logiciel libre, publié sous licence GNU AGPL 3.0 : son code source est consultable
        et réutilisable selon les termes de cette licence sur
        <a :href="LEGAL.repo" target="_blank" rel="noopener">le dépôt GitHub du projet</a>. Le nom « ntwrkperf » et le
        logo n’en font pas partie.
        Les textes, le logo et la présentation de ce site restent la propriété de leur auteur. Toute reproduction en
        dehors de ce que la licence permet demande son accord.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Responsabilité</h2>
      <p>
        Les mesures affichées (disponibilité, temps de réponse, pannes) viennent d’un seul point du réseau, le serveur qui
        héberge ce site. Elles sont données à titre indicatif et ne constituent ni une garantie, ni une preuve, ni un
        engagement de qualité de service des sites surveillés. L’éditeur s’efforce de les tenir exactes et à jour, sans
        pouvoir garantir l’absence d’erreur ou d’interruption.
      </p>
      <p>
        Les adresses des sites surveillés et les liens vers des sites extérieurs sont fournis pour information : l’éditeur
        n’est pas responsable de leur contenu.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Données personnelles</h2>
      <p>
        Le traitement des données personnelles (adresses e-mail des abonnés aux alertes, journaux techniques, préférences
        d’affichage) est décrit dans la page <NuxtLinkLocale to="/confidentialite">Confidentialité</NuxtLinkLocale>.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Droit applicable</h2>
      <p>Le présent site et ses mentions légales sont soumis au droit français.</p>
    </section>

    <section>
      <h2 class="section-title">8. Contact</h2>
      <p>
        Pour toute question, ou pour demander qu’un site ne soit plus surveillé ici :
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>.
      </p>
    </section>
  </LegalDoc>
  <LegalDoc v-else title="Legal notice" intro="The information the law requires of a website: who publishes it, who runs it and who hosts it.">
    <section>
      <h2 class="section-title">1. Publisher of the site</h2>
      <p>The site is published by:</p>
      <dl>
        <dt>Name / company name</dt><dd>{{ LEGAL.publisher }}</dd>
        <dt>Email address</dt><dd><a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a></dd>
      </dl>
    </section>

    <section>
      <h2 class="section-title">2. Publication director</h2>
      <p>The publication director is {{ LEGAL.publisher }}.</p>
    </section>

    <section>
      <h2 class="section-title">3. Host</h2>
      <p>The site is hosted by:</p>
      <dl>
        <dt>Host name</dt><dd>{{ LEGAL.host.name }}</dd>
        <dt>Address</dt><dd>{{ LEGAL.host.address }}</dd>
        <dt>Phone</dt><dd><a :href="`tel:${LEGAL.host.phoneHref}`">{{ LEGAL.host.phone }}</a></dd>
        <dt>Website</dt><dd><a :href="LEGAL.host.url" target="_blank" rel="noopener">{{ LEGAL.host.url }}</a></dd>
      </dl>
      <p>You can contact {{ LEGAL.host.name }} for any information about the hosting of the site.</p>
    </section>

    <section>
      <h2 class="section-title">4. Intellectual property</h2>
      <p>
        The ntwrkperf software is free software, published under the GNU AGPL 3.0 licence: its source code can be read
        and reused under the terms of that licence on
        <a :href="LEGAL.repo" target="_blank" rel="noopener">the project's GitHub repository</a>. The name “ntwrkperf” and the
        logo are not part of it.
        The texts, the logo and the presentation of this site remain the property of their author. Any reproduction
        beyond what the licence allows requires their agreement.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Liability</h2>
      <p>
        The measurements shown (availability, response time, outages) come from a single point of the network, the server that
        hosts this site. They are given for information only and constitute neither a guarantee, nor proof, nor a
        service quality commitment of the monitored sites. The publisher strives to keep them accurate and up to date, without
        being able to guarantee the absence of errors or interruptions.
      </p>
      <p>
        The addresses of the monitored sites and the links to external sites are provided for information: the publisher
        is not responsible for their content.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Personal data</h2>
      <p>
        The processing of personal data (email addresses of alert subscribers, technical logs, display
        preferences) is described on the <NuxtLinkLocale to="/confidentialite">Privacy</NuxtLinkLocale> page.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Governing law</h2>
      <p>This site and its legal notice are governed by French law.</p>
    </section>

    <section>
      <h2 class="section-title">8. Contact</h2>
      <p>
        For any question, or to ask that a site no longer be monitored here:
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>.
      </p>
    </section>
  </LegalDoc>
</template>
