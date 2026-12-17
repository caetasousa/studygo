<script lang="ts">
	import IconButton from '$lib/components/IconButton.svelte';
	import { PESO_PADRAO, juntarTopicos, pareceEmentaCorrida, sugerirTopicos } from '$lib/estudo';
	import NavIcon from './NavIcon.svelte';
	import { sintetizarConteudo } from '$lib/conteudo';
	import { api, type FonteEdital } from '$lib/api';
	import type { ConcursoInput, DisciplinaInput } from '$lib/types';

	let {
		inicial,
		enviando = false,
		erro = null,
		avisos = [],
		textoBotao = 'Salvar concurso',
		// When set, an "extract topics with AI" panel is shown: it reprocesses the
		// edital and fills every discipline that has no topics yet. Only useful when
		// editing an existing concurso (the wizard already does this inline).
		mostrarExtracao = false,
		onsubmit
	}: {
		inicial?: ConcursoInput;
		enviando?: boolean;
		erro?: string | null;
		avisos?: string[];
		textoBotao?: string;
		mostrarExtracao?: boolean;
		onsubmit: (input: ConcursoInput) => void;
	} = $props();

	// ---- AI topic extraction (edit mode) ----
	let editalTexto = $state('');
	let editalPdf = $state<File | null>(null);
	let extraindo = $state(false);
	let extracaoErro = $state<string | null>(null);
	let extracaoOk = $state<string | null>(null);

	async function extrairTemas() {
		const fonte: FonteEdital | null = editalPdf
			? { pdf: editalPdf }
			: editalTexto.trim()
				? { texto: editalTexto.trim() }
				: null;
		if (!fonte) {
			extracaoErro = 'Cole o texto do edital ou anexe o PDF.';
			return;
		}

		extraindo = true;
		extracaoErro = null;
		extracaoOk = null;
		try {
			const nomes = discs.map((d) => d.nome.trim()).filter(Boolean);
			const res = await api.conteudoEdital({ fonte }, cargo.trim(), nomes);
			const mapa = new Map(res.itens.map((it) => [it.nome.trim().toLowerCase(), it.temas]));
			let preenchidas = 0;
			for (const d of discs) {
				if (d.temasTexto.trim()) continue; // não sobrescreve o que já existe
				const t = mapa.get(d.nome.trim().toLowerCase());
				if (t?.length) {
					d.temasTexto = t.join('\n');
					preenchidas++;
				}
			}
			extracaoOk =
				preenchidas > 0
					? `Temas preenchidos em ${preenchidas} disciplina(s). Confira e salve.`
					: 'A IA não retornou temas para as disciplinas ainda vazias.';
		} catch (e) {
			extracaoErro =
				e instanceof Error
					? e.message
					: 'Não foi possível extrair os temas agora — tente de novo em instantes.';
		} finally {
			extraindo = false;
		}
	}

	function vazia(): DisciplinaInput {
		return {
			nome: '',
			bloco: 'esp',
			questoes: 0,
			peso: 0,
			cadernoUrl: '',
			notebookUrl: '',
			temas: [],
			fontes: []
		};
	}

	// The form owns editable copies seeded from `inicial` at mount. Parents only
	// render <ConcursoForm> once `inicial` is resolved, so this is intentional.
	// svelte-ignore state_referenced_locally
	const seed: ConcursoInput = inicial ?? {
		nome: '',
		banca: '',
		cargo: '',
		emoji: '📚',
		prova: '',
		retaFinalDias: 28,
		disciplinas: [vazia()],
		marcos: [],
		conteudo: []
	};

	let nome = $state(seed.nome);
	let banca = $state(seed.banca);
	let cargo = $state(seed.cargo);
	let emoji = $state(seed.emoji || '📚');
	let prova = $state(seed.prova);
	let retaFinalDias = $state(seed.retaFinalDias || 28);

	// Disciplinas — temas/fontes edited as text, split on submit.
	interface DiscForm {
		// Identidade da matéria já cadastrada, guardada intacta e devolvida no
		// submit: sem ela o servidor recria a matéria, e o cronograma e o
		// histórico dela ficam apontando para o nada. Vazia numa matéria nova.
		id: string;
		// Tag do chip do cronograma. Vazia = o servidor decide (mantém a atual,
		// ou deriva do nome numa matéria nova).
		codigo: string;
		nome: string;
		bloco: 'esp' | 'ger';
		questoes: number;
		// 0 = block default (1 ger / 2 esp). A positive value overrides it.
		peso: number;
		// Optional link to this subject's external error notebook.
		cadernoUrl: string;
		notebookUrl: string;
		temasTexto: string;
		fontesTexto: string;
	}

	let discs = $state<DiscForm[]>(
		(seed.disciplinas.length ? seed.disciplinas : [vazia()]).map((d) => ({
			id: d.id ?? '',
			codigo: d.codigo ?? '',
			nome: d.nome,
			bloco: d.bloco,
			questoes: d.questoes,
			peso: d.peso ?? 0,
			cadernoUrl: d.cadernoUrl ?? '',
			notebookUrl: d.notebookUrl ?? '',
			temasTexto: (d.temas ?? []).join('\n'),
			fontesTexto: (d.fontes ?? []).map((f) => `${f.titulo} | ${f.url}`).join('\n')
		}))
	);

	interface MarcoForm {
		data: string;
		dataFim: string;
		titulo: string;
		exigeAcao: boolean;
	}
	let marcos = $state<MarcoForm[]>(
		seed.marcos.map((m) => ({
			data: m.data,
			dataFim: m.dataFim,
			titulo: m.titulo,
			exigeAcao: m.exigeAcao
		}))
	);

	const totalEsp = $derived(
		discs.filter((d) => d.bloco === 'esp').reduce((a, d) => a + (d.questoes || 0), 0)
	);
	const totalGer = $derived(
		discs.filter((d) => d.bloco === 'ger').reduce((a, d) => a + (d.questoes || 0), 0)
	);

	// --- dividir uma ementa corrida em tópicos ---
	// Offered, never applied silently: the user sees the suggestion, edits it and
	// confirms. Stored data is only touched when the form is saved.
	let divisao = $state<{ disc: number; linhas: string[] } | null>(null);

	function podeDividir(texto: string): boolean {
		const linhas = texto.split('\n').filter((l) => l.trim());
		return linhas.some((l) => pareceEmentaCorrida(l));
	}

	function abrirDivisao(i: number) {
		const atual = discs[i].temasTexto.split('\n').filter((l) => l.trim());
		// Long prose lines are split; lines already granular are left alone.
		const linhas = atual.flatMap((l) => (pareceEmentaCorrida(l) ? sugerirTopicos(l) : [l.trim()]));
		divisao = { disc: i, linhas };
	}

	function editarLinhaDivisao(idx: number, valor: string) {
		if (!divisao) return;
		const copia = [...divisao.linhas];
		copia[idx] = valor;
		divisao = { ...divisao, linhas: copia };
	}

	function removerLinhaDivisao(idx: number) {
		if (!divisao) return;
		divisao = { ...divisao, linhas: divisao.linhas.filter((_, n) => n !== idx) };
	}

	function addLinhaDivisao() {
		if (!divisao) return;
		divisao = { ...divisao, linhas: [...divisao.linhas, ''] };
	}

	function aplicarDivisao() {
		if (!divisao) return;
		const limpo = divisao.linhas.map((l) => l.trim()).filter(Boolean);
		if (limpo.length > 0) discs[divisao.disc].temasTexto = limpo.join('\n');
		divisao = null;
	}

	// --- juntar tópicos que o edital separou demais ---
	// O inverso da divisão: "Spring Boot", "Spring Cloud" e "Eureka" viram um
	// tópico só, para o cronograma não gastar um dia em cada. Como lá, a junção
	// vale para o formulário e só chega ao banco quando o concurso é salvo.
	let juncao = $state<{ disc: number; linhas: string[]; escolhidos: number[] } | null>(null);

	const linhasDe = (texto: string) => texto.split('\n').map((l) => l.trim()).filter(Boolean);

	function abrirJuncao(i: number) {
		juncao = { disc: i, linhas: linhasDe(discs[i].temasTexto), escolhidos: [] };
	}

	function escolherParaJuntar(idx: number, sim: boolean) {
		if (!juncao) return;
		const resto = juncao.escolhidos.filter((n) => n !== idx);
		juncao = { ...juncao, escolhidos: sim ? [...resto, idx] : resto };
	}

	function juntarEscolhidos() {
		if (!juncao) return;
		juncao = { ...juncao, linhas: juntarTopicos(juncao.linhas, juncao.escolhidos), escolhidos: [] };
	}

	function aplicarJuncao() {
		if (!juncao) return;
		discs[juncao.disc].temasTexto = juncao.linhas.join('\n');
		juncao = null;
	}

	function addDisc() {
		discs.push({
			id: '',
			codigo: '',
			nome: '',
			bloco: 'esp',
			questoes: 0,
			peso: PESO_PADRAO.esp,
			cadernoUrl: '',
			notebookUrl: '',
			temasTexto: '',
			fontesTexto: ''
		});
	}

	// Changing the group re-applies that group's default weight, unless the user
	// had typed a weight of their own.
	function onBloco(i: number, bloco: 'esp' | 'ger') {
		const d = discs[i];
		const anterior: 'esp' | 'ger' = bloco === 'esp' ? 'ger' : 'esp';
		if (!d.peso || d.peso === PESO_PADRAO[anterior]) d.peso = PESO_PADRAO[bloco];
		d.bloco = bloco;
	}
	function rmDisc(i: number) {
		discs.splice(i, 1);
	}
	function addMarco() {
		marcos.push({ data: '', dataFim: '', titulo: '', exigeAcao: false });
	}
	function rmMarco(i: number) {
		marcos.splice(i, 1);
	}

	function parseFontes(texto: string) {
		return texto
			.split('\n')
			.map((l) => l.trim())
			.filter(Boolean)
			.map((l) => {
				const [titulo, ...resto] = l.split('|');
				return { titulo: titulo.trim(), url: resto.join('|').trim(), tipo: 'lei' };
			});
	}

	function submit(e: SubmitEvent) {
		e.preventDefault();
		const disciplinas: DisciplinaInput[] = discs.map((d) => ({
			id: d.id,
			// Quem normaliza a tag (caixa alta, sem acento, tamanho) é o servidor:
			// a regra do mnemônico tem uma implementação só, e não é esta.
			codigo: d.codigo.trim(),
			nome: d.nome.trim(),
			bloco: d.bloco,
			questoes: Math.max(0, d.questoes || 0),
			peso: Math.max(0, Math.round(d.peso || 0)),
			cadernoUrl: d.cadernoUrl.trim(),
			notebookUrl: d.notebookUrl.trim(),
			temas: d.temasTexto
				.split('\n')
				.map((t) => t.trim())
				.filter(Boolean),
			fontes: parseFontes(d.fontesTexto)
		}));

		const input: ConcursoInput = {
			nome: nome.trim(),
			banca: banca.trim(),
			cargo: cargo.trim(),
			emoji: emoji.trim() || '📚',
			prova,
			retaFinalDias,
			disciplinas,
			marcos: marcos
				.filter((m) => m.data && m.titulo)
				.map((m) => ({
					data: m.data,
					dataFim: m.dataFim,
					titulo: m.titulo.trim(),
					exigeAcao: m.exigeAcao
				})),
			// A ementa é regerada dos temas, para não ficar defasada ao editar.
			conteudo: sintetizarConteudo(disciplinas)
		};
		onsubmit(input);
	}
</script>

<form class="page" onsubmit={submit}>
	{#if erro}<div class="form-error" style="margin-bottom:14px">{erro}</div>{/if}

	{#if avisos.length > 0}
		<div class="callout warn" style="margin-bottom:14px">
			<span class="em"><NavIcon name="alerta" /></span>
			<div>
				<b>Confira antes de salvar:</b>
				<ul style="margin:6px 0 0;padding-left:18px">
					{#each avisos as a (a)}<li>{a}</li>{/each}
				</ul>
			</div>
		</div>
	{/if}

	<div class="card">
		<div class="card-body">
			<h2 class="sec" style="margin-top:0">O concurso</h2>
			<div class="form-grid">
				<div class="field" style="flex:1 1 260px">
					<label for="cf-nome">Nome *</label>
					<input id="cf-nome" type="text" bind:value={nome} required placeholder="TJ-SP — Escrevente" style="width:100%" />
				</div>
				<div class="field">
					<label for="cf-prova">Data da prova *</label>
					<input id="cf-prova" type="date" bind:value={prova} required />
				</div>
				<div class="field">
					<label for="cf-banca">Banca</label>
					<input id="cf-banca" type="text" bind:value={banca} placeholder="VUNESP" />
				</div>
				<div class="field">
					<label for="cf-cargo">Cargo</label>
					<input id="cf-cargo" type="text" bind:value={cargo} />
				</div>
				<div class="field">
					<label for="cf-emoji">Emoji</label>
					<input id="cf-emoji" type="text" bind:value={emoji} maxlength="2" style="width:60px" />
				</div>
				<div class="field">
					<label for="cf-reta">Reta final (dias)</label>
					<input id="cf-reta" type="number" min="7" max="120" step="7" bind:value={retaFinalDias} />
				</div>
			</div>
		</div>
	</div>

	{#if mostrarExtracao}
		<div class="card">
			<div class="card-body">
				<h2 class="sec" style="margin-top:0">Extrair temas com IA</h2>
				<p class="page-sub" style="margin-top:0">
					Cole o edital (a parte de conteúdo programático) ou anexe o PDF. A IA lê e preenche os
					temas de cada disciplina que ainda está <b>sem temas</b> — o que já foi preenchido à mão
					não é tocado.
				</p>

				<div class="field" style="margin-top:10px">
					<label for="cf-edital-pdf">PDF do edital</label>
					<input
						id="cf-edital-pdf"
						type="file"
						accept="application/pdf"
						onchange={(e) => (editalPdf = e.currentTarget.files?.[0] ?? null)}
					/>
				</div>
				<div class="field" style="margin-top:10px">
					<label for="cf-edital-txt">…ou cole o texto do edital</label>
					<textarea
						id="cf-edital-txt"
						rows="6"
						bind:value={editalTexto}
						placeholder={'CONHECIMENTOS ESPECÍFICOS\n1 Língua Portuguesa: 1.1 ...'}
						style="width:100%"
					></textarea>
				</div>

				{#if extracaoErro}
					<div class="form-error" style="margin-top:10px">{extracaoErro}</div>
				{/if}
				{#if extracaoOk}
					<div class="callout" style="margin-top:10px">
						<span class="em"><NavIcon name="info" /></span>
						<div>{extracaoOk}</div>
					</div>
				{/if}

				<button
					type="button"
					class="btn"
					style="margin-top:12px"
					disabled={extraindo}
					onclick={extrairTemas}
				>
					{extraindo ? 'Extraindo…' : 'Extrair temas'}
				</button>
			</div>
		</div>
	{/if}

	<div class="card">
		<div class="card-body">
			<h2 class="sec" style="margin-top:0">
				Disciplinas — {totalGer} gerais + {totalEsp} específicas
			</h2>
			<p class="page-sub" style="margin-top:0">
				Cada questão de <b>específicas</b> vale 2 pontos; de <b>gerais</b>, 1. É essa proporção que
				divide o tempo. Os temas são opcionais — sem eles, o dia mostra o nome da disciplina.
			</p>
			<p class="page-sub" id="cf-tag-dica" style="margin-top:0">
				A <b>tag</b> é o rótulo curto que aparece no cronograma — troque
				<code>MATRA</code> por <code>RLM</code> se preferir. Em branco, ela é criada a partir do
				nome. Duas matérias não podem usar a mesma.
			</p>

			{#each discs as d, i (i)}
				<div class="card" style="margin-top:12px">
					<div class="card-body">
						<div class="form-grid">
							<div class="field" style="flex:1 1 220px">
								<label for="cf-d{i}-nome">Disciplina *</label>
								<input id="cf-d{i}-nome" type="text" bind:value={d.nome} required style="width:100%" />
							</div>
							<div class="field">
								<label for="cf-d{i}-tag">Tag</label>
								<input
									class="tag-in"
									id="cf-d{i}-tag"
									type="text"
									maxlength="6"
									placeholder="auto"
									aria-describedby="cf-tag-dica"
									bind:value={d.codigo}
								/>
							</div>
							<div class="field">
								<label for="cf-d{i}-grupo">Grupo</label>
								<div class="day-sel" id="cf-d{i}-grupo">
									<button
										type="button"
										aria-pressed={d.bloco === 'esp'}
										style="width:auto;padding:0 10px"
										onclick={() => onBloco(i, 'esp')}>Específicas</button
									>
									<button
										type="button"
										aria-pressed={d.bloco === 'ger'}
										style="width:auto;padding:0 10px"
										onclick={() => onBloco(i, 'ger')}>Gerais</button
									>
								</div>
							</div>
							<div class="field">
								<label for="cf-d{i}-q">Questões</label>
								<input id="cf-d{i}-q" type="number" min="0" max="80" step="1" bind:value={d.questoes} />
							</div>
							<div class="field">
								<label for="cf-d{i}-p">Peso</label>
								<input
									id="cf-d{i}-p"
									type="number"
									min="0"
									max="10"
									step="1"
									placeholder={d.bloco === 'esp' ? '2' : '1'}
									bind:value={d.peso}
								/>
							</div>
							<div class="field" style="justify-content:flex-end">
								<button
									type="button"
									class="btn danger"
									disabled={discs.length <= 1}
									onclick={() => rmDisc(i)}>Remover</button
								>
							</div>
						</div>

						<details style="margin-top:10px">
							<summary style="cursor:pointer;font-size:13px;color:var(--text-muted)">
								Temas, fontes e links (opcional)
							</summary>
							<div class="form-grid" style="margin-top:10px">
								<div class="field" style="flex:1 1 100%">
									<label for="cf-d{i}-caderno">Caderno de erros — link</label>
									<input
										id="cf-d{i}-caderno"
										type="url"
										inputmode="url"
										bind:value={d.cadernoUrl}
										placeholder="https://www.tecconcursos.com.br/questoes/caderno/..."
										style="width:100%"
									/>
									<p class="page-sub" style="margin:4px 0 0;font-size:12px">
										Onde você guarda os erros desta matéria (TEC, Qconcursos, um documento).
										Aparece como atalho no bloco de revisão do dia.
									</p>
								</div>
								<div class="field" style="flex:1 1 100%">
									<label for="cf-d{i}-notebook">NotebookLM — link</label>
									<input
										id="cf-d{i}-notebook"
										type="url"
										inputmode="url"
										bind:value={d.notebookUrl}
										placeholder="https://notebooklm.google.com/notebook/..."
										style="width:100%"
									/>
									<p class="page-sub" style="margin:4px 0 0;font-size:12px">
										O notebook que você criou com o dossiê desta matéria. Os dois links
										também podem ser colados direto do cronograma, ao registrar o estudo.
									</p>
								</div>
								<div class="field" style="flex:1 1 320px">
									<label for="cf-d{i}-temas">Tópicos — um por linha</label>
									<textarea
										id="cf-d{i}-temas"
										rows="4"
										bind:value={d.temasTexto}
										placeholder={'Crase\nConcordância verbal\nRegência nominal'}
										style="width:100%"
									></textarea>
									{#if podeDividir(d.temasTexto)}
										<p class="dica-dividir">
											Um tópico aqui reúne a ementa inteira, então o cronograma trata a
											matéria como um bloco só.
											<button type="button" class="btn" onclick={() => abrirDivisao(i)}>
												Dividir em tópicos…
											</button>
										</p>
									{/if}
									{#if linhasDe(d.temasTexto).length > 1}
										<p class="dica-dividir">
											<button type="button" class="btn" onclick={() => abrirJuncao(i)}>
												Juntar tópicos…
											</button>
										</p>
									{/if}
								</div>
								<div class="field" style="flex:1 1 320px">
									<label for="cf-d{i}-fontes">Leis / materiais — "título | link" por linha</label>
									<textarea
										id="cf-d{i}-fontes"
										rows="4"
										bind:value={d.fontesTexto}
										placeholder={'Lei 8.112/90 | https://planalto.gov.br/...\nCF/88 arts. 37-41 | https://...'}
										style="width:100%"
									></textarea>
								</div>
							</div>
						</details>
					</div>
				</div>
			{/each}

			<button type="button" class="btn" style="margin-top:12px" onclick={addDisc}>+ disciplina</button>
		</div>
	</div>

	<div class="card">
		<div class="card-body">
			<h2 class="sec" style="margin-top:0">Datas do edital (opcional)</h2>
			{#each marcos as m, i (i)}
				<div class="form-grid" style="margin-top:8px">
					<div class="field">
						<label for="cf-m{i}-data">Data</label>
						<input id="cf-m{i}-data" type="date" bind:value={m.data} />
					</div>
					<div class="field">
						<label for="cf-m{i}-fim">Até (período)</label>
						<input id="cf-m{i}-fim" type="date" bind:value={m.dataFim} />
					</div>
					<div class="field" style="flex:1 1 240px">
						<label for="cf-m{i}-t">Descrição</label>
						<input id="cf-m{i}-t" type="text" bind:value={m.titulo} style="width:100%" />
					</div>
					<div class="field">
						<label for="cf-m{i}-a">Exige ação</label>
						<input id="cf-m{i}-a" type="checkbox" class="checkbox" bind:checked={m.exigeAcao} />
					</div>
					<div class="field" style="justify-content:flex-end">
						<IconButton icon="fechar" label="Remover data" tom="perigo" onclick={() => rmMarco(i)} />
					</div>
				</div>
			{/each}
			<button type="button" class="btn" style="margin-top:12px" onclick={addMarco}>+ data</button>
		</div>
	</div>

	<div style="margin-top:18px;display:flex;gap:12px">
		<button type="submit" class="btn primary" disabled={enviando}>
			{enviando ? 'Salvando…' : textoBotao}
		</button>
	</div>
</form>

<svelte:window
	onkeydown={(e) => {
		if (e.key !== 'Escape') return;
		divisao = null;
		juncao = null;
	}}
/>

{#if divisao}
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div
		class="dlg-fundo"
		role="presentation"
		onclick={(e) => {
			if (e.target === e.currentTarget) divisao = null;
		}}
	>
		<div class="dlg" role="dialog" aria-modal="true" aria-labelledby="dlg-div-t">
			<h2 id="dlg-div-t" class="sec" style="margin-top:0">Dividir em tópicos</h2>
			<p class="page-sub" style="margin-top:0">
				Sugestão a partir da ementa. Edite, remova ou acrescente linhas — cada uma vira um
				tópico do cronograma. Nada é alterado até você salvar o concurso.
			</p>

			<ol class="dlg-linhas">
				{#each divisao.linhas as linha, idx (idx)}
					<li>
						<span class="dlg-num">{idx + 1}</span>
						<input
							type="text"
							value={linha}
							aria-label="Tópico {idx + 1}"
							oninput={(e) => editarLinhaDivisao(idx, e.currentTarget.value)}
						/>
						<IconButton
							icon="fechar"
							label="Remover tópico {idx + 1}"
							tom="perigo"
							onclick={() => removerLinhaDivisao(idx)}
						/>
					</li>
				{/each}
			</ol>

			<div style="display:flex;gap:10px;flex-wrap:wrap;margin-top:14px">
				<button type="button" class="btn" onclick={addLinhaDivisao}>+ tópico</button>
				<span style="flex:1"></span>
				<button type="button" class="btn" onclick={() => (divisao = null)}>Cancelar</button>
				<button type="button" class="btn primary" onclick={aplicarDivisao}>
					Usar {divisao.linhas.filter((l) => l.trim()).length} tópicos
				</button>
			</div>
		</div>
	</div>
{/if}

{#if juncao}
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div
		class="dlg-fundo"
		role="presentation"
		onclick={(e) => {
			if (e.target === e.currentTarget) juncao = null;
		}}
	>
		<div class="dlg" role="dialog" aria-modal="true" aria-labelledby="dlg-jun-t">
			<h2 id="dlg-jun-t" class="sec" style="margin-top:0">Juntar tópicos</h2>
			<p class="page-sub" style="margin-top:0">
				Marque os tópicos que são um assunto só e junte-os: viram um tópico, no lugar do
				primeiro, separados por ponto e vírgula. Dá para juntar mais de um grupo. Nada é
				alterado até você salvar o concurso.
			</p>

			<ol class="dlg-linhas">
				{#each juncao.linhas as linha, idx (`${idx}:${linha}`)}
					<li class="jun">
						<span class="dlg-num">{idx + 1}</span>
						<label>
							<input
								type="checkbox"
								checked={juncao.escolhidos.includes(idx)}
								onchange={(e) => escolherParaJuntar(idx, e.currentTarget.checked)}
							/>
							{linha}
						</label>
					</li>
				{/each}
			</ol>

			<div style="display:flex;gap:10px;flex-wrap:wrap;margin-top:14px">
				<button
					type="button"
					class="btn"
					disabled={juncao.escolhidos.length < 2}
					onclick={juntarEscolhidos}
				>
					Juntar {juncao.escolhidos.length < 2 ? 'os marcados' : `${juncao.escolhidos.length} tópicos`}
				</button>
				<span style="flex:1"></span>
				<button type="button" class="btn" onclick={() => (juncao = null)}>Cancelar</button>
				<button type="button" class="btn primary" onclick={aplicarJuncao}>
					Usar {juncao.linhas.length} tópicos
				</button>
			</div>
		</div>
	</div>
{/if}

<style>
	/* A tag é curta e vira maiúscula ao ser gravada — o campo já a mostra assim,
	   para que o que se digita seja o que aparece no chip do cronograma. */
	.tag-in {
		width: 88px;
		font-family: var(--font-mono);
		text-transform: uppercase;
		letter-spacing: 0.06em;
	}
	.dica-dividir {
		margin: 8px 0 0;
		font-size: 12px;
		line-height: 1.5;
		color: var(--text-muted);
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.dlg-fundo {
		position: fixed;
		inset: 0;
		background: rgba(20, 18, 14, 0.45);
		display: grid;
		place-items: center;
		padding: 20px;
		z-index: 60;
	}
	.dlg {
		background: var(--bg-card);
		border: 1px solid var(--border);
		border-radius: 10px;
		padding: 20px;
		width: min(680px, 100%);
		max-height: 84vh;
		overflow-y: auto;
		box-shadow: var(--shadow-pop);
	}
	.dlg-linhas {
		list-style: none;
		margin: 14px 0 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	.dlg-linhas li {
		display: grid;
		grid-template-columns: 2em minmax(0, 1fr) auto;
		align-items: center;
		gap: 8px;
	}
	.dlg-num {
		font-family: var(--font-mono);
		font-size: 11px;
		color: var(--text-faint);
		text-align: right;
	}
	.dlg-linhas input {
		width: 100%;
	}
	.dlg-linhas li.jun {
		grid-template-columns: 2em minmax(0, 1fr);
	}
	.jun label {
		display: flex;
		align-items: baseline;
		gap: 8px;
		cursor: pointer;
		line-height: 1.45;
	}
	.jun input {
		width: auto;
		flex: none;
	}
</style>
