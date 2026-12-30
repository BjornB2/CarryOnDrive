(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const catalogue = window.COD_CATALOGUE || [];
  const t=(source,values={})=>window.COD_I18N?.t(source,values)||source.replace(/\{(\w+)\}/g,(all,key)=>Object.hasOwn(values,key)?String(values[key]):all);
  const locale=()=>window.COD_I18N?.locale||"en";
  let selectedCountry="NL";
  function countryName(country){try{return new Intl.DisplayNames([locale()],{type:"region"}).of(country.code)||country.name;}catch{return country.name;}}
  const countrySelect = $("country-select");
  function countryOptions(){
    const collator=new Intl.Collator(locale());
    countrySelect.replaceChildren(...[...catalogue].sort((a,b)=>collator.compare(countryName(a),countryName(b))).map(country=>{
      const option=document.createElement('option');option.value=country.code;option.textContent=countryName(country);return option;
    }));
    for(const button of document.querySelectorAll('[data-country]')){
      const country=catalogue.find(c=>c.code===button.dataset.country);if(country)button.textContent=countryName(country);
    }
  }
  countryOptions();
  function selectCountry(code) {
    const country = catalogue.find((row) => row.code === code);
    if (!country) return;
    selectedCountry=code;
    countrySelect.value = code;
    document
      .querySelectorAll("[data-country]")
      .forEach((button) =>
        button.setAttribute(
          "aria-pressed",
          String(button.dataset.country === code),
        ),
      );
    $("country-name").textContent = countryName(country);
    const title = document.createElement("h4");
    title.textContent = t("Official preparedness sources");
    const content = $("country-documents");
    content.replaceChildren(title);
    if (country.documents.length) {
      const list = document.createElement("ul");
      for (const doc of country.documents) {
        const li = document.createElement("li");
        li.textContent = doc.title;
        const details = document.createElement("small");
        let language = doc.language;
        try {
          language = new Intl.DisplayNames([locale()], { type: "language" }).of(
            language,
          );
        } catch {}
        details.textContent = `${language} · ${doc.publisher}`;
        li.append(details);
        list.append(li);
      }
      content.append(list);
    } else {
      const p = document.createElement("p");
      p.textContent = t("Official source website listed. An offline PDF has not yet been verified for this country.");
      content.append(p);
    }
    $("country-water").textContent = country.water
      ? t("Optional water-layer choices: {count}. Coverage varies by layer and region.",{count:new Intl.NumberFormat(locale()).format(country.water)})
      : t("No additional verified water layer is listed for this country in the current selection.");
    $("country-authority").href = country.url;
  }
  countrySelect.addEventListener("change", () =>
    selectCountry(countrySelect.value),
  );
  document
    .querySelectorAll("[data-country]")
    .forEach((button) =>
      button.addEventListener("click", () =>
        selectCountry(button.dataset.country),
      ),
    );
  selectCountry("NL");

  const shots = {
    search: ["search-results", "Search saved material", "Actual offline search in the example library. Matching passages link back to the saved documents."],
    reading: ["reading", "Read a saved document", "An original English demonstration document, opened locally from the library."],
    answer: ["ai-answer", "A local AI answer with sources", "A genuine local model response about the example library, with a source reference you can open. AI can still be wrong."],
    maps: [
      "europe-maps",
      "European maps",
      "Country maps at three detail levels, with the extra download size visible before you commit.",
    ],
    languages: [
      "countries-languages",
      "Countries and languages",
      "Choose the interface language, preferred reading languages and countries independently.",
    ],
    profiles: [
      "profiles",
      "Library profiles",
      "Combine starting profiles, then adjust the sources and level of detail for your own library.",
    ],
    guides: [
      "documents",
      "Practical sources",
      "Original publications and source metadata, with language and category filters.",
    ],
    water: [
      "water-layers",
      "Water layers",
      "Country-specific water layers, with their publisher, licence and download size. Coverage is source-dependent.",
    ],
    ai: [
      "local-ai",
      "Local AI models",
      "Model choices with estimated AI memory and recommended total RAM. Apple Silicon models are clearly labelled.",
    ],
    tools: [
      "supply-planner",
      "Supply planning",
      "Practical planning tools alongside your offline sources. Example settings, not a personal inventory.",
    ],
  };
  const tabs = [...document.querySelectorAll("[data-shot]")];
  function showShot(tab, focus = false) {
    const shot = shots[tab.dataset.shot];
    if (!shot) return;
    for (const item of tabs) {
      const selected = item === tab;
      item.setAttribute("aria-selected", String(selected));
      item.tabIndex = selected ? 0 : -1;
    }
    $("gallery-image").src = `assets/screenshots/${shot[0]}.png`;
    $("gallery-image").alt = t("{title} — actual English desktop interface",{title:t(shot[1])});
    $("gallery-open").dataset.image = $("gallery-image").getAttribute("src");
    $("gallery-open").dataset.caption = t(shot[1]);
    $("gallery-caption").textContent = t(shot[2]);
    $("gallery-panel").setAttribute("aria-labelledby", tab.id);
    if (focus) tab.focus();
  }
  for (const tab of tabs) {
    tab.addEventListener("click", () => showShot(tab));
    tab.addEventListener("keydown", (event) => {
      const index = tabs.indexOf(tab);
      let next;
      if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
      if (event.key === "ArrowLeft")
        next = (index - 1 + tabs.length) % tabs.length;
      if (event.key === "Home") next = 0;
      if (event.key === "End") next = tabs.length - 1;
      if (next !== undefined) {
        event.preventDefault();
        showShot(tabs[next], true);
      }
    });
  }
  const dialog = $("screenshot-dialog");
  let opener;
  document.querySelectorAll(".screenshot-open").forEach((button) =>
    button.addEventListener("click", () => {
      opener = button;
      $("expanded-image").src = button.dataset.image;
      $("expanded-image").alt = button.dataset.caption;
      $("screenshot-title").textContent = button.dataset.caption;
      dialog.showModal();
      document.body.style.overflow = "hidden";
    }),
  );
  $("close-screenshot").addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) {
      const r = dialog.getBoundingClientRect();
      if (
        event.clientX < r.left ||
        event.clientX > r.right ||
        event.clientY < r.top ||
        event.clientY > r.bottom
      )
        dialog.close();
    }
  });
  dialog.addEventListener("close", () => {
    document.body.style.overflow = "";
    opener?.focus({ preventScroll: true });
  });

  const release = window.COD_RELEASE || {};
  const repository = /^[-\w.]+\/[-\w.]+$/.test(release.repository || "")
    ? `https://github.com/${release.repository}`
    : null;
  const releaseTag = typeof release.tag === "string" && /^[\w.-]+$/.test(release.tag) ? release.tag : null;
  for (const link of document.querySelectorAll("[data-repository]")) {
    if (repository) link.dataset.futureHref = repository;
    if (repository && release.repositoryPublished) {
      link.href = repository;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
    } else link.textContent = t("GitHub repository");
  }
  for (const link of document.querySelectorAll("[data-platform]")) {
    const asset = release.assets?.[link.dataset.platform];
    const safeAsset = typeof asset === "string" && /^[\w.-]+\.zip$/.test(asset);
    const target =
      repository && safeAsset && releaseTag
        ? `${repository}/releases/download/${encodeURIComponent(releaseTag)}/${asset}`
        : null;
    if (target) {
      link.dataset.futureHref = target;
      link.title = t("Download file: {asset}",{asset});
    }
    if (
      target &&
      release.published &&
      release.repositoryPublished &&
      releaseTag
    ) {
      link.href = target;
      link.querySelector(".download-state").textContent = t("Download ZIP ↗");
    } else {
      link.href = "#release-status";
      link.addEventListener("click", () => {
        const note = $("release-status");
        note.classList.remove("flash");
        void note.offsetWidth;
        note.classList.add("flash");
        note.tabIndex = -1;
        note.focus({ preventScroll: true });
      });
    }
  }
  if (
    repository &&
    release.published &&
    release.repositoryPublished &&
    releaseTag
  ) {
    $("release-status").querySelector("strong").textContent =
      t("Public release {tag}",{tag:release.tag});
    $("release-status").querySelector("p").textContent =
      t("Download your launcher below. Content, maps and models are selected separately in the app.");
    $("publication-status").textContent =
      t("Independent project · Bjornb2/CarryOnDrive");
  }
  function refreshRelease(){
    const published=!!(repository&&release.published&&release.repositoryPublished&&releaseTag);
    for(const link of document.querySelectorAll('[data-repository]'))link.textContent=t(repository&&release.repositoryPublished?'View the project on GitHub ↗':'GitHub repository');
    for(const link of document.querySelectorAll('[data-platform]')){
      const asset=release.assets?.[link.dataset.platform];
      const available=published&&!!link.dataset.futureHref;
      if(link.dataset.futureHref)link.title=available?t('Download ZIP ↗')+' · '+asset:t('Download file: {asset}',{asset});
      link.querySelector('.download-state').textContent=available?t('Download ZIP ↗'):t('Unavailable')+' ↗';
    }
    for(const link of document.querySelectorAll('[data-release-notes]')){
      if(repository&&releaseTag)link.dataset.futureHref=`${repository}/releases/tag/${encodeURIComponent(releaseTag)}`;
      link.href=published?link.dataset.futureHref:'#release-status';
      link.setAttribute('aria-disabled',String(!published));
      if(published){link.target='_blank';link.rel='noopener noreferrer';}else{link.removeAttribute('target');link.removeAttribute('rel');}
    }
    $('release-status').querySelector('strong').textContent=published?t('Public release {tag}',{tag:release.tag}):t('Downloads are temporarily unavailable.');
    $('release-status').querySelector('p').textContent=published?t('Download your launcher below. Content, maps and models are selected separately in the app.'):t('Open the project on GitHub to find the current release and source code.');
    $('publication-status').textContent=published?t('Independent project · Bjornb2/CarryOnDrive'):t('Independent project · BjornB2/CarryOnDrive');
  }
  refreshRelease();
  window.addEventListener('cod:languagechange',()=>{
    countryOptions();selectCountry(selectedCountry);
    const active=tabs.find(tab=>tab.getAttribute('aria-selected')==='true');if(active)showShot(active);
    refreshRelease();
    if(dialog.open&&opener){$('screenshot-title').textContent=opener.dataset.caption;$('expanded-image').alt=opener.dataset.caption;}
  });
})();
