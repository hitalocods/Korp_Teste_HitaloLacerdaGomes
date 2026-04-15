import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatListModule } from '@angular/material/list';
import { MatSelectModule } from '@angular/material/select';
import { ApiService } from '../../services/api';

@Component({
  selector: 'app-notas',
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    MatButtonModule,
    MatCardModule,
    MatFormFieldModule,
    MatInputModule,
    MatListModule,
    MatSelectModule
  ],
  templateUrl: './notas.html',
  styleUrl: './notas.css'
})
export class NotasComponent implements OnInit {
  private api = inject(ApiService);

  notas: any[] = [];
  produtos: any[] = [];
  erro = '';
  sucesso = '';
  loadingCriar = false;
  loadingImprimirId: number | null = null;
  
  notasExpandidas: Set<number> = new Set();

  novaNota = {
    cnpj: '',
    itens: [
      {
        produtoId: null as number | null,
        quantidade: null as number | null
      }
    ]
  };

  ngOnInit(): void {
    this.carregar();
    this.carregarProdutos();
  }

  carregar(): void {
    this.api.getNotas().subscribe({
      next: (res: any) => {
        this.notas = res;
      },
      error: (err) => {
        this.erro = 'Erro ao carregar notas.';
        console.error(err);
      }
    });
  }

  carregarProdutos(): void {
    this.api.getProdutos().subscribe({
      next: (res: any) => {
        this.produtos = res;
      },
      error: (err) => {
        console.error(err);
      }
    });
  }

  adicionarItem(): void {
    this.novaNota.itens.push({ produtoId: null, quantidade: null });
  }

  removerItem(index: number): void {
    if (this.novaNota.itens.length === 1) {
      return;
    }
    this.novaNota.itens.splice(index, 1);
  }

  criar(): void {
    this.erro = '';
    this.sucesso = '';

    const itensInvalidos = this.novaNota.itens.some(
      (item) =>
        item.produtoId === null ||
        item.produtoId <= 0 ||
        item.quantidade === null ||
        item.quantidade <= 0
    );

    if (this.novaNota.itens.length === 0 || itensInvalidos) {
      this.erro = 'Informe produto e quantidade válidos para todos os itens.';
      return;
    }

    this.loadingCriar = true;

    const payload = {
      cnpj: this.novaNota.cnpj,
      itens: this.novaNota.itens.map((item) => ({
        produtoId: item.produtoId as number,
        quantidade: item.quantidade as number
      }))
    };

    this.api.criarNota(payload).subscribe({
      next: (nota: any) => {
        this.loadingCriar = false;
        this.sucesso = `Nota ${nota.numero} criada com sucesso.`;
        this.novaNota = {
          cnpj: '',
          itens: [
            {
              produtoId: null,
              quantidade: null
            }
          ]
        };
        this.carregar();
      },
      error: (err) => {
        this.loadingCriar = false;
        this.erro = err?.error?.error || 'Erro ao criar nota.';
        console.error(err);
      }
    });
  }

  imprimir(id: number): void {
    this.erro = '';
    this.sucesso = '';
    this.loadingImprimirId = id;

    this.api.imprimirNota(id).subscribe({
      next: (nota: any) => {
        this.loadingImprimirId = null;
        this.sucesso = `Nota ${nota.numero} impressa com sucesso e fechada.`;
        this.carregar();
      },
      error: (err) => {
        this.loadingImprimirId = null;
        this.erro = err?.error?.error || 'Erro ao imprimir nota.';
        console.error(err);
      }
    });
  }

  toggleExpandirNota(notaId: number): void {
    if (this.notasExpandidas.has(notaId)) {
      this.notasExpandidas.delete(notaId);
    } else {
      this.notasExpandidas.add(notaId);
    }
  }

  isNotaExpandida(notaId: number): boolean {
    return this.notasExpandidas.has(notaId);
  }

  getNomeProduto(produtoId: number): string {
    const produto = this.produtos.find(p => p.id === produtoId);
    return produto ? `${produto.codigo} - ${produto.descricao}` : 'Produto não encontrado';
  }
}