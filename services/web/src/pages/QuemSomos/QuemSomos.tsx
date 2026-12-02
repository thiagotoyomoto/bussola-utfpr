import './QuemSomos.css'
import type { NavigateToPage } from '../../types'

interface QuemSomosProps {
  onNavigate: NavigateToPage
  onSignIn: () => void
  isLoggedIn: boolean
}

function QuemSomos({ onNavigate, onSignIn, isLoggedIn }: QuemSomosProps) {
  return (
    <div className="page-shell page-shell--home">
      <main className="home-main" id="main-content" tabIndex={-1}>
        <section className="about" id="sobre" aria-labelledby="about-title">
          <h1 className="about__heading" id="about-title">
            <img className="about__logo" src="/bussola.png" alt="" aria-hidden="true" />
            <span>Quem somos?</span>
          </h1>

          <div className="about__content">
            <p className="about__description">
              O <strong>BÚSSOLA</strong> (Busca Sobre Orientação baseada no Lattes) é uma plataforma desenvolvida para apoiar estudantes do Departamento Acadêmico de Informática 
              <br />(DAINF-CT) da UTFPR – Câmpus Curitiba (UTFPR-CT) na busca por orientadores de Trabalho de Conclusão de Curso (TCC).
              <br />
              <br />
              Para isso, o BÚSSOLA integra dados públicos do Currículo Lattes a informações sobre temas de TCC e disponibilidade 
              para orientação em um grafo de conhecimento navegável. Assim, você pode consultar áreas de atuação, explorar conexões acadêmicas 
              e identificar orientadores compatíveis com os seus interesses de pesquisa.
              <br />
              <br />
              <strong>Status do projeto:</strong> A plataforma completa ainda não está oficialmente no ar, mas você já pode explorar o 
              Grafo de Conhecimento e testar as consultas por áreas de atuação e docentes.
            </p>

            <div className="about__actions">
              <button
                className="button button--primary"
                type="button"
                onClick={() =>
                  isLoggedIn
                    ? onNavigate('encontrar-orientacao')
                    : onSignIn()
                }
              >
                Consultar Bússola
              </button>
              {!isLoggedIn && (
                <button className="button" type="button" onClick={onSignIn}>
                  Entrar
                </button>
              )}
            </div>
          </div>
        </section>
      </main>
    </div>
  )
}

export default QuemSomos
