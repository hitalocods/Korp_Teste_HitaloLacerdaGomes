import { Routes } from '@angular/router';
import { ProdutosComponent } from './pages/produtos/produtos';
import { NotasComponent } from './pages/notas/notas';

export const routes: Routes = [
  { path: '', redirectTo: 'produtos', pathMatch: 'full' },
  { path: 'produtos', component: ProdutosComponent },
  { path: 'notas', component: NotasComponent }
];